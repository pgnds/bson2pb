package bson2pb

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// float64(math.MaxInt64) rounds up to 2^63, so compare against these instead.
const (
	twoTo63 = 1 << 63
	twoTo64 = 1 << 64
)

var (
	errTruncated          = errors.New("truncated")
	errInvalidLength      = errors.New("invalid length")
	errUnsupportedType    = errors.New("unsupported type")
	errInvalidStringBytes = errors.New("invalid string bytes")
	errInvalidUTF8        = errors.New("invalid utf8")
	errInvalidBool        = errors.New("invalid bool")
	errInvalidInt32       = errors.New("invalid int32")
	errInvalidInt64       = errors.New("invalid int64")
	errInvalidDouble      = errors.New("invalid double")
	errInvalidBinary      = errors.New("invalid binary")
	errIntOverflow        = errors.New("int overflow")
	errNotWholeNumber     = errors.New("not whole number")
	errNegativeUnsigned   = errors.New("negative unsigned")
)

// readDocHeader reads the length prefix of a BSON document
func readDocHeader(raw []byte) (length int32, rest []byte, err error) {
	if len(raw) < 4 {
		return 0, nil, errTruncated
	}

	length = int32(binary.LittleEndian.Uint32(raw[:4]))
	if length < 5 {
		return 0, nil, errInvalidLength
	}

	return length, raw[4:], nil
}

// readHeader reds the start of one element (type byte and it's key)
func readHeader(src []byte) (typ byte, key []byte, rest []byte, err error) {
	if len(src) < 1 {
		return 0, nil, nil, errTruncated
	}

	keyEnd := bytes.IndexByte(src[1:], 0)
	if keyEnd < 0 {
		return 0, nil, nil, errTruncated
	}

	typ = src[0]
	key = src[1 : keyEnd+1]
	rest = src[keyEnd+2:]

	return typ, key, rest, nil
}

// readValue splits the value of BSON type off the front of src without
// decoding it, returning the value bytes and the remainder.
func readValue(typ byte, src []byte) (val []byte, rest []byte, err error) {
	size := 0

	switch typ {
	case 0x10: // int32
		size = 4
	case 0x02, 0x0D, 0x0E: // string, JavaScript, symbol
		if len(src) < 4 {
			return nil, nil, errTruncated
		}
		strLen := int32(binary.LittleEndian.Uint32(src[:4]))
		if strLen < 1 {
			return nil, nil, errInvalidLength
		}
		if int(strLen) > len(src)-4 {
			return nil, nil, errTruncated
		}
		size = 4 + int(strLen)
	case 0x08: // bool
		size = 1
	case 0x07: // ObjectID
		size = 12
	case 0x1, 0x09, 0x11, 0x12: // double, datetime, timestamp, int64
		size = 8
	case 0x13: // decimal128
		size = 16
	case 0x0A, 0x06, 0xFF, 0x7F: // null, undefined, minkey, maxkey
		size = 0
	case 0x05: // binary
		if len(src) < 4 {
			return nil, nil, errTruncated
		}
		n := int32(binary.LittleEndian.Uint32(src[:4]))
		if n < 0 {
			return nil, nil, errInvalidLength
		}
		if int(n) > len(src)-5 {
			return nil, nil, errTruncated
		}
		size = 4 + 1 + int(n)
	case 0x03, 0x04: // document, array
		if len(src) < 4 {
			return nil, nil, errTruncated
		}
		n := int32(binary.LittleEndian.Uint32(src[:4]))
		if n < 5 {
			return nil, nil, errInvalidLength
		}
		if int(n) > len(src) {
			return nil, nil, errTruncated
		}
		size = int(n)
	case 0x0B: // regex
		patternEnd := bytes.IndexByte(src, 0x00)
		if patternEnd < 0 {
			return nil, nil, errTruncated
		}
		optionsEnd := bytes.IndexByte(src[patternEnd+1:], 0x00)
		if optionsEnd < 0 {
			return nil, nil, errTruncated
		}
		size = patternEnd + optionsEnd + 2
	case 0x0C: // DBPointer (deprecated)
		if len(src) < 4 {
			return nil, nil, errTruncated
		}
		strLen := int32(binary.LittleEndian.Uint32(src[:4]))
		if strLen < 1 {
			return nil, nil, errInvalidLength
		}
		if int(strLen) > len(src)-4 {
			return nil, nil, errTruncated
		}
		size = 4 + int(strLen) + 12
	case 0x0F: // Javascript code with scope (deprecated)
		if len(src) < 4 {
			return nil, nil, errTruncated
		}
		n := int32(binary.LittleEndian.Uint32(src[:4]))
		if n < 14 {
			return nil, nil, errInvalidLength
		}
		size = int(n)
	default:
		return nil, nil, errUnsupportedType
	}

	if len(src) < size {
		return nil, nil, errTruncated
	}

	return src[:size], src[size:], nil
}

func readStringBytes(val []byte) ([]byte, error) {
	if len(val) < 5 {
		return nil, errInvalidStringBytes
	}
	if val[len(val)-1] != 0x00 {
		return nil, errInvalidStringBytes
	}
	return val[4 : len(val)-1], nil
}

func readBool(val []byte) (bool, error) {
	if len(val) != 1 || (val[0] != 0 && val[0] != 1) {
		return false, errInvalidBool
	}
	return val[0] == 1, nil
}

func readInt32(val []byte) (int32, error) {
	if len(val) != 4 {
		return 0, errInvalidInt32
	}

	return int32(binary.LittleEndian.Uint32(val)), nil
}

func readInt64(val []byte) (int64, error) {
	if len(val) != 8 {
		return 0, errInvalidInt64
	}

	return int64(binary.LittleEndian.Uint64(val)), nil
}

func readDouble(val []byte) (float64, error) {
	if len(val) != 8 {
		return 0.0, errInvalidDouble
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(val)), nil
}

// readBinary returns the data of a BSON binary value, unwrapping the deprecated 0x02 subtype.
func readBinary(val []byte) ([]byte, error) {
	if len(val) < 5 {
		return nil, errInvalidBinary
	}
	n := int32(binary.LittleEndian.Uint32(val[:4]))
	if n != int32(len(val)-5) {
		return nil, errInvalidBinary
	}

	// subtype 0x02 ("old binary") repeats the length inside the data
	if val[4] == 0x02 {
		if len(val) < 9 {
			return nil, errInvalidBinary
		}
		oldBinaryN := int32(binary.LittleEndian.Uint32(val[5:9]))
		if oldBinaryN != int32(len(val)-9) {
			return nil, errInvalidBinary
		}
		return val[9:], nil
	}

	return val[5:], nil
}

func doubleToInt32(f float64) (int32, error) {
	if f < math.MinInt32 || f > math.MaxInt32 {
		return 0, errIntOverflow
	}
	if f != math.Trunc(f) {
		return 0, errNotWholeNumber
	}
	return int32(f), nil
}

func doubleToInt64(f float64) (int64, error) {
	if f < math.MinInt64 || f >= twoTo63 {
		return 0, errIntOverflow
	}
	if f != math.Trunc(f) {
		return 0, errNotWholeNumber
	}
	return int64(f), nil
}

func doubleToUint32(f float64) (uint32, error) {
	if f < 0 {
		return 0, errNegativeUnsigned
	}
	if f > math.MaxUint32 {
		return 0, errIntOverflow
	}
	if f != math.Trunc(f) {
		return 0, errNotWholeNumber
	}
	return uint32(f), nil
}

func doubleToUint64(f float64) (uint64, error) {
	if f < 0 {
		return 0, errNegativeUnsigned
	}
	if f >= twoTo64 {
		return 0, errIntOverflow
	}
	if f != math.Trunc(f) {
		return 0, errNotWholeNumber
	}
	return uint64(f), nil
}

func readInt32OrDouble(typ byte, val []byte) (int32, error) {
	var v int32
	var err error

	switch typ {
	case 0x10:
		v, err = readInt32(val)
	case 0x01:
		var d float64
		d, err = readDouble(val)
		if err != nil {
			return 0, err
		}
		v, err = doubleToInt32(d)
	case 0x12:
		var i64 int64
		i64, err = readInt64(val)
		if err != nil {
			return 0, err
		}
		if i64 < math.MinInt32 || i64 > math.MaxInt32 {
			return 0, errIntOverflow
		}
		v = int32(i64)
	default:
		err = fmt.Errorf("malformed value: want int32, int64 or double, got BSON type 0x%02x", typ)
	}

	return v, err
}

func readUint32OrDouble(typ byte, val []byte) (uint32, error) {
	var v uint32
	var err error

	switch typ {
	case 0x10:
		var i32 int32
		i32, err = readInt32(val)
		if err != nil {
			return 0, err
		}
		if i32 < 0 {
			return 0, errNegativeUnsigned
		}
		v = uint32(i32)
	case 0x01:
		var d float64
		d, err = readDouble(val)
		if err != nil {
			return 0, err
		}
		v, err = doubleToUint32(d)
	case 0x12:
		var i64 int64
		i64, err = readInt64(val)
		if err != nil {
			return 0, err
		}
		if i64 < 0 {
			return 0, errNegativeUnsigned
		}
		if i64 > math.MaxUint32 {
			return 0, errIntOverflow
		}
		v = uint32(i64)
	default:
		err = fmt.Errorf(
			"malformed value: want int32, int64 or double, got BSON type 0x%02x", typ)
	}

	return v, err
}

func readUint64OrDouble(typ byte, val []byte) (uint64, error) {
	var v uint64
	var err error

	switch typ {
	case 0x01:
		var d float64
		d, err = readDouble(val)
		if err != nil {
			return 0, err
		}
		v, err = doubleToUint64(d)
	case 0x10:
		var i32 int32
		i32, err = readInt32(val)
		if err != nil {
			return 0, err
		}
		if i32 < 0 {
			return 0, errNegativeUnsigned
		}
		v = uint64(i32)
	case 0x12:
		var i64 int64
		i64, err = readInt64(val)
		if err != nil {
			return 0, err
		}
		if i64 < 0 {
			return 0, errNegativeUnsigned
		}
		v = uint64(i64)
	default:
		err = fmt.Errorf(
			"malformed value: want int32, int64 or double, got BSON type 0x%02x", typ)
	}

	return v, err
}

func readDoubleOrInt(typ byte, val []byte) (float64, error) {
	var v float64
	var err error

	switch typ {
	case 0x10:
		var i32 int32
		i32, err = readInt32(val)
		if err != nil {
			return 0, err
		}
		v = float64(i32)
	case 0x01:
		v, err = readDouble(val)
		if err != nil {
			return 0, err
		}
	case 0x12:
		var i64 int64
		i64, err = readInt64(val)
		if err != nil {
			return 0, err
		}
		v = float64(i64)
	default:
		err = fmt.Errorf(
			"malformed value: want double, int32 or int64, got BSON type 0x%02x", typ)
	}

	return v, err
}

func readInt64OrInt32(typ byte, val []byte) (int64, error) {
	var v int64
	var err error

	switch typ {
	case 0x01:
		var d float64
		d, err = readDouble(val)
		if err != nil {
			return 0, err
		}
		v, err = doubleToInt64(d)
	case 0x10:
		var i32 int32
		i32, err = readInt32(val)
		if err != nil {
			return 0, err
		}
		v = int64(i32)
	case 0x12:
		v, err = readInt64(val)
		if err != nil {
			return 0, err
		}
	default:
		err = fmt.Errorf(
			"malformed value: want int32, int64 or double, got BSON type 0x%02x", typ)
	}

	return v, err
}
