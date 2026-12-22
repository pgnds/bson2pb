//go:generate protoc --go_out=. --go_opt=paths=source_relative testpb/test.proto
package bson2pb

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"unsafe"

	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type shape uint8

const (
	shapeScalar shape = iota
	shapeMessage
	shapeList
	shapeMap
	shapeOneof
)

var emptyBuf = [0]byte{}
var errFloatOverflow = errors.New("float overflow")
var errTimestampFraction = errors.New("timestamp has more than 9 fractional-second digits")

var plans sync.Map
var plansMu sync.Mutex

func newOf[T any]() unsafe.Pointer { return unsafe.Pointer(new(T)) }

var wrapperNew = map[protoreflect.FullName]func() unsafe.Pointer{
	"google.protobuf.DoubleValue": newOf[wrapperspb.DoubleValue],
	"google.protobuf.FloatValue":  newOf[wrapperspb.FloatValue],
	"google.protobuf.Int64Value":  newOf[wrapperspb.Int64Value],
	"google.protobuf.UInt64Value": newOf[wrapperspb.UInt64Value],
	"google.protobuf.Int32Value":  newOf[wrapperspb.Int32Value],
	"google.protobuf.UInt32Value": newOf[wrapperspb.UInt32Value],
	"google.protobuf.BoolValue":   newOf[wrapperspb.BoolValue],
	"google.protobuf.StringValue": newOf[wrapperspb.StringValue],
	"google.protobuf.BytesValue":  newOf[wrapperspb.BytesValue],
}

type msgPlan struct {
	byName       map[string]*fieldPlan
	typ          reflect.Type
	wrapperValue *fieldPlan
	newWrapper   func() unsafe.Pointer
	isTimestamp  bool
}

type fieldPlan struct {
	fd       protoreflect.FieldDescriptor
	goTyp    reflect.Type
	wrapTyp  reflect.Type
	msg      *msgPlan
	mapVal   *fieldPlan
	offset   uintptr
	elemSize uintptr
	shape    shape
	kind     protoreflect.Kind
	keyKind  protoreflect.Kind
}

type decoder struct {
	sb   strings.Builder
	hint int // len(rest), used for the first Grow
}

func (d *decoder) str(v []byte) string {
	if len(v) == 0 {
		return "" // don't pin the buffer for empty strings
	}
	if d.sb.Cap() == 0 {
		d.sb.Grow(d.hint) // grow lazily: documents with no strings pay nothing
	}
	start := d.sb.Len()
	d.sb.Write(v)
	return d.sb.String()[start:]
}

// Convert decodes raw into a new M and returns it.
func Convert[M any, PM interface {
	*M
	proto.Message
}](raw bson.Raw) (PM, error) {
	msg := PM(new(M))
	m := msg.ProtoReflect()

	length, rest, err := readDocHeader(raw)
	if err != nil {
		return nil, fmt.Errorf("bson2pb: malformed document: %w", err)
	}

	// if truncated continue and decode anyway so that
	// error names the field where there is a cutoff.
	truncated := int(length) > len(raw)
	if !truncated {
		rest = raw[4:length]
	}

	d := &decoder{hint: len(rest)}

	err = d.decodeDocument(unsafe.Pointer(msg), planFor(m.Descriptor(), reflect.TypeFor[M]()), rest)
	if err != nil {
		return nil, fmt.Errorf("bson2pb: %w", err)
	}
	if truncated {
		return nil, fmt.Errorf("bson2pb: malformed document: %w", errTruncated)
	}

	return msg, nil
}

func planFor(md protoreflect.MessageDescriptor, rt reflect.Type) *msgPlan {
	v, ok := plans.Load(md)
	if ok {
		return v.(*msgPlan)
	}

	plansMu.Lock()
	defer plansMu.Unlock()
	v, ok = plans.Load(md)
	if ok {
		return v.(*msgPlan)
	}

	seen := make(map[protoreflect.MessageDescriptor]*msgPlan)
	p := buildPlan(md, seen, rt)
	plans.Store(md, p)
	return p
}

func buildPlan(
	md protoreflect.MessageDescriptor,
	seen map[protoreflect.MessageDescriptor]*msgPlan,
	rt reflect.Type) *msgPlan {
	p, ok := seen[md]
	if ok {
		return p
	}

	p = &msgPlan{
		byName: make(map[string]*fieldPlan),
		typ:    rt,
	}
	seen[md] = p
	fields := md.Fields()

	if md.FullName() == "google.protobuf.Timestamp" {
		p.isTimestamp = true
	}

	msf := map[protoreflect.FieldNumber]reflect.StructField{}
	oneofs := map[protoreflect.Name]reflect.StructField{}
	for i := 0; rt != nil && i < rt.NumField(); i++ {
		sf := rt.Field(i)

		// one ofs don't store a field number.
		if name := sf.Tag.Get("protobuf_oneof"); name != "" {
			oneofs[protoreflect.Name(name)] = sf
			continue
		}

		parts := strings.Split(sf.Tag.Get("protobuf"), ",")
		if len(parts) < 2 {
			continue
		}
		key, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		msf[protoreflect.FieldNumber(key)] = sf
	}

	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		fp := &fieldPlan{fd: fd}

		sf, ok := msf[fd.Number()]
		if ok {
			fp.offset = sf.Offset
		}

		od := fd.ContainingOneof()
		isOneof := od != nil && !od.IsSynthetic()
		if isOneof {
			isf := oneofs[od.Name()]
			fp.goTyp = isf.Type
			// set offset to start on shared interfae field
			fp.offset = isf.Offset

			probe := reflect.New(rt).Interface().(proto.Message).ProtoReflect()
			probe.Set(fd, probe.NewField(fd))
			iface := reflect.ValueOf(probe.Interface()).Elem().FieldByIndex(isf.Index)
			fp.wrapTyp = iface.Elem().Type().Elem()

		}

		fp.kind = fd.Kind()
		if fp.kind == protoreflect.MessageKind &&
			(!fd.IsMap() || fd.MapValue().Kind() == protoreflect.MessageKind) {
			var childType reflect.Type
			if ok {
				childType = sf.Type.Elem()
				if fd.IsList() || fd.IsMap() {
					childType = childType.Elem()
				}
			} else if isOneof {
				childType = fp.wrapTyp.Field(0).Type.Elem()
			}

			if fd.IsMap() {
				fp.msg = buildPlan(fd.MapValue().Message(), seen, childType)
			} else {
				fp.msg = buildPlan(fd.Message(), seen, childType)
			}
		}

		if isOneof {
			fp.shape = shapeOneof
		} else if od != nil &&
			fp.kind != protoreflect.MessageKind && fp.kind != protoreflect.BytesKind {
			fp.shape = shapeOneof
			fp.goTyp = sf.Type
			fp.wrapTyp = sf.Type.Elem()
		} else if fd.IsList() {
			fp.shape = shapeList
			fp.goTyp = sf.Type
			fp.elemSize = sf.Type.Elem().Size()
		} else if fd.IsMap() {
			fp.mapVal = &fieldPlan{
				fd:   fd.MapValue(),
				kind: fd.MapValue().Kind(),
				msg:  fp.msg,
			}
			fp.keyKind = fd.MapKey().Kind()
			fp.shape = shapeMap
			fp.goTyp = sf.Type
		} else if fp.kind == protoreflect.MessageKind {
			fp.shape = shapeMessage
		} else {
			fp.shape = shapeScalar
		}

		p.byName[string(fd.Name())] = fp
	}

	// is this message a wrapper type (e.g. StringValue)?
	if newFn, ok := wrapperNew[md.FullName()]; ok {
		p.wrapperValue = p.byName["value"]
		p.newWrapper = newFn
	}

	return p
}

func (d *decoder) decodeDocument(base unsafe.Pointer, mp *msgPlan, rest []byte) error {
	var typ byte
	var err error
	var key, val []byte

	for {
		if len(rest) == 0 {
			return fmt.Errorf("malformed document: %w", errTruncated)
		}
		if rest[0] == 0x00 {
			if len(rest) != 1 {
				return fmt.Errorf("malformed document: %w", errInvalidLength)
			}

			return nil
		}

		typ, key, rest, err = readHeader(rest)
		if err != nil {
			return fmt.Errorf("malformed element: %w", err)
		}

		val, rest, err = readValue(typ, rest)
		if err != nil {
			return fmt.Errorf("field %q: malformed value: %w", key, err)
		}

		if typ == 0x0A || typ == 0x0C || typ == 0x0E || typ == 0x0F {
			continue
		}

		fp, ok := mp.byName[string(key)]
		if !ok {
			continue
		}

		ptr := unsafe.Add(base, fp.offset)

		switch fp.shape {
		case shapeScalar:
			err = d.decodeScalar(ptr, fp, typ, val)
		case shapeMessage:
			err = d.decodeMessage(ptr, fp, typ, val)
		case shapeList:
			err = d.decodeList(ptr, fp, typ, val)
		case shapeMap:
			err = d.decodeMap(ptr, fp, typ, val)
		case shapeOneof:
			w := reflect.New(fp.wrapTyp)
			if fp.kind == protoreflect.MessageKind {
				err = d.decodeMessage(w.UnsafePointer(), fp, typ, val)
			} else {
				err = d.decodeScalar(w.UnsafePointer(), fp, typ, val)
			}
			if err == nil {
				reflect.NewAt(fp.goTyp, ptr).Elem().Set(w)
			}
		default:
			return fmt.Errorf("direct: shape not supported")
		}

		if err != nil {
			return fmt.Errorf("field %q: %w", key, err)
		}
	}
}

func (d *decoder) decodeScalar(ptr unsafe.Pointer, fp *fieldPlan, typ byte, val []byte) error {
	switch fp.kind {
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		v, err := readInt32OrDouble(typ, val)
		if err != nil {
			return err
		}
		*(*int32)(ptr) = v
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		v, err := readInt64OrInt32(typ, val)
		if err != nil {
			return err
		}
		*(*int64)(ptr) = v
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		v, err := readUint32OrDouble(typ, val)
		if err != nil {
			return err
		}
		*(*uint32)(ptr) = v
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		v, err := readUint64OrDouble(typ, val)
		if err != nil {
			return err
		}
		*(*uint64)(ptr) = uint64(v)
	case protoreflect.BoolKind:
		if typ != 0x08 {
			return fmt.Errorf("malformed value: want bool, got BSON type 0x%02x", typ)
		}
		v, err := readBool(val)
		if err != nil {
			return err
		}
		*(*bool)(ptr) = v
	case protoreflect.DoubleKind, protoreflect.FloatKind:
		v, err := readDoubleOrInt(typ, val)
		if err != nil {
			return err
		}

		switch fp.kind {
		case protoreflect.DoubleKind:
			*(*float64)(ptr) = v
		default:
			f32 := float32(v)
			if math.IsInf(float64(f32), 0) && !math.IsInf(v, 0) {
				return errFloatOverflow
			}
			*(*float32)(ptr) = f32
		}
	case protoreflect.StringKind:
		var s string
		switch typ {
		case 0x02:
			v, err := readStringBytes(val)
			if err != nil {
				return err
			}
			if !utf8.Valid(v) {
				return errInvalidUTF8
			}
			s = d.str(v)
		case 0x07: // ObjectId
			var tmp [24]byte
			hex.Encode(tmp[:], val)
			s = d.str(tmp[:])
		default:
			return fmt.Errorf("malformed value: want string or ObjectId, got BSON type 0x%02x", typ)
		}
		*(*string)(ptr) = s
	case protoreflect.BytesKind:
		var v []byte
		switch typ {
		case 0x05:
			var err error
			v, err = readBinary(val)
			if err != nil {
				return err
			}
		case 0x07: // ObjectId
			v = val
		default:
			return fmt.Errorf("malformed value: want binary or ObjectId, got BSON type 0x%02x", typ)
		}
		*(*[]byte)(ptr) = append(emptyBuf[:], v...)
	case protoreflect.EnumKind:
		var v int32
		var err error

		switch typ {
		case 0x10, 0x12, 0x01:
			v, err = readInt32OrDouble(typ, val)
			if err != nil {
				return err
			}
		case 0x02:
			var s []byte
			s, err = readStringBytes(val)
			if err != nil {
				return err
			}
			e := fp.fd.Enum().Values().ByName(protoreflect.Name(s))
			if e == nil {
				return fmt.Errorf("unknown enum name: %q", s)
			}
			v = int32(e.Number())
		default:
			return fmt.Errorf(
				"malformed value: want int32, double or string, got BSON type 0x%02x", typ)
		}
		*(*int32)(ptr) = v
	default:
		return fmt.Errorf("decode scalar: not support yet")
	}
	return nil
}

func (d *decoder) decodeMessage(ptr unsafe.Pointer, fp *fieldPlan, typ byte, val []byte) error {
	if fp.msg.isTimestamp && (typ == 0x09 || typ == 0x02) {
		var s int64
		var ns int32

		switch typ {
		case 0x09:
			var ms int64
			epochTime, err := readInt64(val)
			if err != nil {
				return fmt.Errorf("malformed timestamp: %w", err)
			}

			s, ms = epochTime/1_000, epochTime%1_000
			if ms < 0 {
				s -= 1
				ms += 1000
			}
			ns = int32(ms * 1_000_000)
		case 0x02:
			b, err := readStringBytes(val)
			if err != nil {
				return fmt.Errorf("malformed string timestamp: %w", err)
			}
			str := string(b)
			t, err := time.Parse(time.RFC3339Nano, str)
			if err != nil {
				return fmt.Errorf("malformed RFC3339 timestamp: %w", err)
			}
			i := strings.LastIndexByte(str, '.')  // start of subsecond field
			j := strings.LastIndexAny(str, "Z-+") // start of timezone field
			if i >= 0 && j >= i && j-i > len(".999999999") {
				return errTimestampFraction
			}
			s, ns = t.Unix(), int32(t.Nanosecond())
		}

		ts := &timestamppb.Timestamp{Seconds: s, Nanos: ns}
		err := ts.CheckValid()
		if err != nil {
			return fmt.Errorf("timestamp out of range: %w", err)
		}
		*(**timestamppb.Timestamp)(ptr) = ts
		return nil
	} else if fp.msg.wrapperValue != nil && typ != 0x03 {
		child := *(*unsafe.Pointer)(ptr)
		if child == nil {
			child = fp.msg.newWrapper()
		}
		vp := fp.msg.wrapperValue
		err := d.decodeScalar(unsafe.Add(child, vp.offset), vp, typ, val)
		if err != nil {
			return err
		}
		*(*unsafe.Pointer)(ptr) = child
		return nil
	} else if typ != 0x03 {
		return fmt.Errorf("malformed value: want document, got BSON type 0x%02x", typ)
	}

	// catch duplicate keys. protobuf says merge them.
	var child = *(*unsafe.Pointer)(ptr)
	if child == nil {
		child = reflect.New(fp.msg.typ).UnsafePointer()
		*(*unsafe.Pointer)(ptr) = child
	}

	return d.decodeDocument(child, fp.msg, val[4:])
}

func (d *decoder) decodeList(ptr unsafe.Pointer, fp *fieldPlan, typ byte, val []byte) error {
	if typ != 0x04 {
		return fmt.Errorf("malformed value: want array, got BSON type 0x%02x", typ)
	}

	var elemTyp byte
	var err error
	var key, elemVal []byte
	rest := val[4:]
	start := 0

	var list reflect.Value
	if rest[0] != 0x00 {
		elemTyp, key, rest, err = readHeader(rest)
		if err != nil {
			return fmt.Errorf("malformed element: %w", err)
		}

		elemVal, rest, err = readValue(elemTyp, rest)
		if err != nil {
			return fmt.Errorf("element %s: malformed value: %w", key, err)
		}

		firstElementSize := len(val[4:]) - len(rest)
		bodySize := len(val) - 5 // 4 bytes length, 1 byte terminator
		listSizeEst := bodySize / firstElementSize
		list = reflect.NewAt(fp.goTyp, ptr).Elem()

		// handle duplicate keys. append second list at the end of the existing
		start = list.Len()
		list.Grow(listSizeEst)

		err = d.decodeElement(list, start, fp, elemTyp, elemVal)
		if err != nil {
			return fmt.Errorf("element %s: %w", key, err)
		}
	}

	for i := start + 1; ; i++ {
		if len(rest) == 0 {
			return fmt.Errorf("malformed array: %w", errTruncated)
		}
		if rest[0] == 0x00 {
			if len(rest) != 1 {
				return fmt.Errorf("malformed array: %w", errInvalidLength)
			}

			if list.IsValid() {
				list.SetLen(i)
			}
			return nil
		}

		elemTyp, key, rest, err = readHeader(rest)
		if err != nil {
			return fmt.Errorf("malformed element: %w", err)
		}

		elemVal, rest, err = readValue(elemTyp, rest)
		if err != nil {
			return fmt.Errorf("element %s: malformed value: %w", key, err)
		}

		err = d.decodeElement(list, i, fp, elemTyp, elemVal)
		if err != nil {
			return fmt.Errorf("element %s: %w", key, err)
		}
	}
}

func (d *decoder) decodeElement(list reflect.Value, i int, fp *fieldPlan, elemTyp byte, elemVal []byte) error {
	if i == list.Cap() {
		list.SetLen(i)
		list.Grow(1)
	}

	elementAddr := unsafe.Add(list.UnsafePointer(), uintptr(i)*fp.elemSize)

	if fp.kind == protoreflect.MessageKind {
		return d.decodeMessage(elementAddr, fp, elemTyp, elemVal)
	} else {
		return d.decodeScalar(elementAddr, fp, elemTyp, elemVal)
	}
}

func (d *decoder) decodeMap(ptr unsafe.Pointer, fp *fieldPlan, typ byte, val []byte) error {
	if typ != 0x03 {
		return fmt.Errorf("malformed value: want map, got BSON type 0x%02x", typ)
	}

	m := reflect.NewAt(fp.goTyp, ptr).Elem()
	if m.IsNil() {
		m.Set(reflect.MakeMap(fp.goTyp))
	}

	var elemTyp byte
	var err error
	var key, elemVal []byte

	rest := val[4:]
	k := reflect.New(fp.goTyp.Key()).Elem()
	v := reflect.New(fp.goTyp.Elem()).Elem()
	kptr, vptr := k.Addr().UnsafePointer(), v.Addr().UnsafePointer()

	for {
		if len(rest) == 0 {
			return fmt.Errorf("malformed map: %w", errTruncated)
		}
		if rest[0] == 0x00 {
			if len(rest) != 1 {
				return fmt.Errorf("malformed map: %w", errInvalidLength)
			}
			break
		}

		elemTyp, key, rest, err = readHeader(rest)
		if err != nil {
			return fmt.Errorf("malformed element: %w", err)
		}

		elemVal, rest, err = readValue(elemTyp, rest)
		if err != nil {
			return fmt.Errorf("element %q: malformed value: %w", key, err)
		}

		err = d.decodeMapKey(kptr, fp.keyKind, key)
		if err != nil {
			return fmt.Errorf("element %q: %w", key, err)
		}

		if fp.mapVal.kind == protoreflect.MessageKind {
			// reset so each key gets its own message
			v.SetZero()
			err = d.decodeMessage(vptr, fp.mapVal, elemTyp, elemVal)
		} else {
			err = d.decodeScalar(vptr, fp.mapVal, elemTyp, elemVal)
		}
		if err != nil {
			return fmt.Errorf("element %q: %w", key, err)
		}

		m.SetMapIndex(k, v)
	}

	return nil
}

func (d *decoder) decodeMapKey(ptr unsafe.Pointer, keyKind protoreflect.Kind, key []byte) error {
	mapKey := d.str(key)

	switch keyKind {
	case protoreflect.StringKind:
		*(*string)(ptr) = mapKey
	case protoreflect.BoolKind:
		switch mapKey {
		case "true":
			*(*bool)(ptr) = true
		case "false":
			*(*bool)(ptr) = false
		default:
			return fmt.Errorf("invalid bool key %q", key)
		}
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind:
		i, err := strconv.ParseInt(mapKey, 10, 32)
		if err != nil {
			return fmt.Errorf("invalid %s key: %w", keyKind, err)
		}
		*(*int32)(ptr) = int32(i)
	case protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		i, err := strconv.ParseInt(mapKey, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid %s key: %w", keyKind, err)
		}
		*(*int64)(ptr) = i
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind:
		u, err := strconv.ParseUint(mapKey, 10, 32)
		if err != nil {
			return fmt.Errorf("invalid %s key: %w", keyKind, err)
		}
		*(*uint32)(ptr) = uint32(u)
	case protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		u, err := strconv.ParseUint(mapKey, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid %s key: %w", keyKind, err)
		}
		*(*uint64)(ptr) = uint64(u)
	default:
		return fmt.Errorf("map key kind %s not supported", keyKind)
	}

	return nil
}
