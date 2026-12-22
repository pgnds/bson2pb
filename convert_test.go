package bson2pb_test

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	bson2pb "github.com/pgnds/bson2pb"
	"github.com/pgnds/bson2pb/testpb"
)

func doc(d bson.D) bson.Raw {
	b, err := bson.Marshal(d)
	if err != nil {
		panic(err)
	}
	return b
}

func badBool() bson.Raw {
	b := doc(bson.D{{Key: "be_kind", Value: true}})
	b[len(b)-2] = 0x02
	return b
}

func badOldBinary() bson.Raw {
	b := doc(bson.D{{Key: "googly_eye_pixels", Value: bson.Binary{Subtype: 0x02, Data: []byte("abc")}}})
	b[len(b)-8] = 0x09
	return b
}

type convertCase struct {
	name    string
	raw     bson.Raw
	want    *testpb.EverythingEverywhereAllAtOnce
	wantErr string
}

func runConvertCases(t *testing.T, cases []convertCase) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := bson2pb.Convert[testpb.EverythingEverywhereAllAtOnce](c.raw)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("want error containing %q, got %v", c.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !proto.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestConvert(t *testing.T) {
	cases := []convertCase{
		{
			name: "empty document",
			raw:  doc(bson.D{}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "simple string",
			raw:  doc(bson.D{{Key: "alter_ego", Value: "Alice"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "Alice"},
		},
		{
			name: "unknown key skipped",
			raw:  doc(bson.D{{Key: "alter_ego", Value: "Alice"}, {Key: "extra", Value: 1}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "Alice"},
		},
		{
			name: "empty string",
			raw:  doc(bson.D{{Key: "alter_ego", Value: ""}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "wrong case",
			raw:  doc(bson.D{{Key: "Alter_Ego", Value: "Alice"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name:    "wrong type",
			raw:     doc(bson.D{{Key: "alter_ego", Value: 42}}),
			wantErr: "malformed",
		},
		{
			name:    "truncated bytes",
			raw:     doc(bson.D{{Key: "alter_ego", Value: "Alice"}})[:20],
			wantErr: "alter_ego",
		},
		{
			name:    "invalid utf8",
			raw:     doc(bson.D{{Key: "alter_ego", Value: "Al\xffce"}}),
			wantErr: "invalid utf8",
		},
		{
			name: "simple bool",
			raw:  doc(bson.D{{Key: "be_kind", Value: true}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BeKind: true},
		},
		{
			name: "simple bool - false",
			raw:  doc(bson.D{{Key: "be_kind", Value: false}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BeKind: false},
		},
		{
			name: "two fields",
			raw: doc(bson.D{
				{Key: "alter_ego", Value: "Alice"},
				{Key: "be_kind", Value: true},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "Alice", BeKind: true},
		},
		{
			name:    "bool - wrong type",
			raw:     doc(bson.D{{Key: "be_kind", Value: "yes"}}),
			wantErr: "malformed",
		},
		{
			name:    "bool into string field",
			raw:     doc(bson.D{{Key: "alter_ego", Value: true}}),
			wantErr: "malformed",
		},
		{
			name:    "bool invalid byte",
			raw:     badBool(),
			wantErr: "invalid bool",
		},
		{
			name:    "bool truncated",
			raw:     doc(bson.D{{Key: "be_kind", Value: true}})[:13],
			wantErr: "be_kind",
		},
		{
			name: "simple int32",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: 32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 32},
		},
		{
			name:    "int32 - wrong type",
			raw:     doc(bson.D{{Key: "hot_dog_fingers", Value: "32"}}),
			wantErr: "malformed",
		},
		{
			name: "int32 - from int64",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: int64(32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 32},
		},
		{
			name: "int32 - from int64 max",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: int64(math.MaxInt32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: math.MaxInt32},
		},
		{
			name: "int32 - from int64 min",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: int64(math.MinInt32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: math.MinInt32},
		},
		{
			name:    "int32 - from int64 overflow",
			raw:     doc(bson.D{{Key: "hot_dog_fingers", Value: int64(math.MaxInt32 + 1)}}),
			wantErr: "int overflow",
		},
		{
			name:    "int32 - from int64 underflow",
			raw:     doc(bson.D{{Key: "hot_dog_fingers", Value: int64(math.MinInt32 - 1)}}),
			wantErr: "int overflow",
		},
		{
			name: "sint32 - from int64 negative",
			raw:  doc(bson.D{{Key: "tax_refund", Value: int64(-5)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxRefund: -5},
		},
		{
			name: "sfixed32 - from int64 negative",
			raw:  doc(bson.D{{Key: "googly_eyes", Value: int64(-7)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyes: -7},
		},
		{
			name: "int32 - zero",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: 0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 0},
		},
		{
			name: "int32 - negative",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: -1}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: -1},
		},
		{
			name: "int32 - min",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: math.MinInt32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: math.MinInt32},
		},
		{
			name: "int32 - max",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: math.MaxInt32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: math.MaxInt32},
		},
		{
			name:    "int32 truncated",
			raw:     doc(bson.D{{Key: "hot_dog_fingers", Value: 123}})[:24],
			wantErr: "malformed value: truncated",
		},
		{
			name: "uint32",
			raw:  doc(bson.D{{Key: "laundry_loads", Value: 32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{LaundryLoads: 32},
		},
		{
			name: "uint32 - zero",
			raw:  doc(bson.D{{Key: "laundry_loads", Value: 0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{LaundryLoads: 0},
		},
		{
			name: "uint32 - max",
			raw:  doc(bson.D{{Key: "laundry_loads", Value: math.MaxInt32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{LaundryLoads: math.MaxInt32},
		},
		{
			name:    "uint32 - negative",
			raw:     doc(bson.D{{Key: "laundry_loads", Value: -1}}),
			wantErr: "negative unsigned",
		},
		{
			name: "uint32 - from int64",
			raw:  doc(bson.D{{Key: "laundry_loads", Value: int64(32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{LaundryLoads: 32},
		},
		{
			name: "uint32 - from int64 above MaxInt32",
			raw:  doc(bson.D{{Key: "laundry_loads", Value: int64(math.MaxInt32 + 1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{LaundryLoads: math.MaxInt32 + 1},
		},
		{
			name: "uint32 - from int64 max",
			raw:  doc(bson.D{{Key: "laundry_loads", Value: int64(math.MaxUint32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{LaundryLoads: math.MaxUint32},
		},
		{
			name:    "uint32 - from int64 negative",
			raw:     doc(bson.D{{Key: "laundry_loads", Value: int64(-1)}}),
			wantErr: "negative unsigned",
		},
		{
			name:    "uint32 - from int64 overflow",
			raw:     doc(bson.D{{Key: "laundry_loads", Value: int64(math.MaxUint32 + 1)}}),
			wantErr: "int overflow",
		},
		{
			name: "fixed32",
			raw:  doc(bson.D{{Key: "sentient_rocks", Value: 32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{SentientRocks: 32},
		},
		{
			name: "fixed32 - zero",
			raw:  doc(bson.D{{Key: "sentient_rocks", Value: 0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{SentientRocks: 0},
		},
		{
			name: "fixed32 - max",
			raw:  doc(bson.D{{Key: "sentient_rocks", Value: math.MaxInt32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{SentientRocks: math.MaxInt32},
		},
		{
			name:    "fixed32 - negative",
			raw:     doc(bson.D{{Key: "sentient_rocks", Value: -1}}),
			wantErr: "negative unsigned",
		},
		{
			name: "fixed32 - from int64",
			raw:  doc(bson.D{{Key: "sentient_rocks", Value: int64(32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{SentientRocks: 32},
		},
		{
			name:    "fixed32 - from int64 overflow",
			raw:     doc(bson.D{{Key: "sentient_rocks", Value: int64(math.MaxUint32 + 1)}}),
			wantErr: "int overflow",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertInt64(t *testing.T) {
	cases := []convertCase{
		{
			name: "simple",
			raw:  doc(bson.D{{Key: "universes", Value: int64(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: 64},
		},
		{
			name:    "string value",
			raw:     doc(bson.D{{Key: "universes", Value: "64"}}),
			wantErr: "malformed",
		},
		{
			name: "int32 value",
			raw:  doc(bson.D{{Key: "universes", Value: int32(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: 64},
		},
		{
			name: "int32 negative",
			raw:  doc(bson.D{{Key: "universes", Value: int32(-64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: -64},
		},
		{
			name: "double value",
			raw:  doc(bson.D{{Key: "universes", Value: 64.0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: 64},
		},
		{
			name:    "double fraction",
			raw:     doc(bson.D{{Key: "universes", Value: 64.5}}),
			wantErr: "not whole number",
		},
		{
			name:    "double overflow",
			raw:     doc(bson.D{{Key: "universes", Value: 9223372036854775808.0}}),
			wantErr: "int overflow",
		},
		{
			name: "zero",
			raw:  doc(bson.D{{Key: "universes", Value: int64(0)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: 0},
		},
		{
			name: "negative",
			raw:  doc(bson.D{{Key: "universes", Value: int64(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: -1},
		},
		{
			name: "min",
			raw:  doc(bson.D{{Key: "universes", Value: int64(math.MinInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: math.MinInt64},
		},
		{
			name: "max",
			raw:  doc(bson.D{{Key: "universes", Value: int64(math.MaxInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Universes: math.MaxInt64},
		},
		{
			name:    "truncated",
			raw:     doc(bson.D{{Key: "universes", Value: int64(123)}})[:19],
			wantErr: "malformed value: truncated",
		},
		{
			name: "sint64",
			raw:  doc(bson.D{{Key: "verse_jumps", Value: int64(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseJumps: 64},
		},
		{
			name: "sint64 negative",
			raw:  doc(bson.D{{Key: "verse_jumps", Value: int64(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseJumps: -1},
		},
		{
			name: "sint64 min",
			raw:  doc(bson.D{{Key: "verse_jumps", Value: int64(math.MinInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseJumps: math.MinInt64},
		},
		{
			name: "sint64 max",
			raw:  doc(bson.D{{Key: "verse_jumps", Value: int64(math.MaxInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseJumps: math.MaxInt64},
		},
		{
			name: "sfixed64",
			raw:  doc(bson.D{{Key: "everything_bagel", Value: int64(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{EverythingBagel: 64},
		},
		{
			name: "sfixed64 negative",
			raw:  doc(bson.D{{Key: "everything_bagel", Value: int64(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{EverythingBagel: -1},
		},
		{
			name: "sfixed64 min",
			raw:  doc(bson.D{{Key: "everything_bagel", Value: int64(math.MinInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{EverythingBagel: math.MinInt64},
		},
		{
			name: "sfixed64 max",
			raw:  doc(bson.D{{Key: "everything_bagel", Value: int64(math.MaxInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{EverythingBagel: math.MaxInt64},
		},
		{
			name: "uint64",
			raw:  doc(bson.D{{Key: "tax_receipts", Value: int64(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxReceipts: 64},
		},
		{
			name: "uint64 zero",
			raw:  doc(bson.D{{Key: "tax_receipts", Value: int64(0)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxReceipts: 0},
		},
		{
			name: "uint64 max",
			raw:  doc(bson.D{{Key: "tax_receipts", Value: int64(math.MaxInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxReceipts: math.MaxInt64},
		},
		{
			name:    "uint64 negative",
			raw:     doc(bson.D{{Key: "tax_receipts", Value: int64(-1)}}),
			wantErr: "negative unsigned",
		},
		{
			name: "uint64 int32 value",
			raw:  doc(bson.D{{Key: "tax_receipts", Value: int32(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxReceipts: 64},
		},
		{
			name:    "uint64 int32 negative",
			raw:     doc(bson.D{{Key: "tax_receipts", Value: int32(-1)}}),
			wantErr: "negative unsigned",
		},
		{
			name: "uint64 double value",
			raw:  doc(bson.D{{Key: "tax_receipts", Value: 64.0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxReceipts: 64},
		},
		{
			name: "uint64 double above int64 max",
			raw:  doc(bson.D{{Key: "tax_receipts", Value: 9223372036854775808.0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{TaxReceipts: 1 << 63},
		},
		{
			name:    "uint64 double overflow",
			raw:     doc(bson.D{{Key: "tax_receipts", Value: 18446744073709551616.0}}),
			wantErr: "int overflow",
		},
		{
			name:    "uint64 double negative",
			raw:     doc(bson.D{{Key: "tax_receipts", Value: -1.0}}),
			wantErr: "negative unsigned",
		},
		{
			name:    "uint64 double fraction",
			raw:     doc(bson.D{{Key: "tax_receipts", Value: 64.5}}),
			wantErr: "not whole number",
		},
		{
			name: "fixed64",
			raw:  doc(bson.D{{Key: "alpha_verses", Value: int64(64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlphaVerses: 64},
		},
		{
			name: "fixed64 zero",
			raw:  doc(bson.D{{Key: "alpha_verses", Value: int64(0)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlphaVerses: 0},
		},
		{
			name: "fixed64 max",
			raw:  doc(bson.D{{Key: "alpha_verses", Value: int64(math.MaxInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlphaVerses: math.MaxInt64},
		},
		{
			name:    "fixed64 negative",
			raw:     doc(bson.D{{Key: "alpha_verses", Value: int64(-1)}}),
			wantErr: "negative unsigned",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertDouble(t *testing.T) {
	cases := []convertCase{
		{
			name: "simple",
			raw:  doc(bson.D{{Key: "improbability", Value: 1.5}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: 1.5},
		},
		{
			name: "negative",
			raw:  doc(bson.D{{Key: "improbability", Value: -2.5}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: -2.5},
		},
		{
			name: "zero",
			raw:  doc(bson.D{{Key: "improbability", Value: 0.0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: 0.0},
		},
		{
			name: "max",
			raw:  doc(bson.D{{Key: "improbability", Value: math.MaxFloat64}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: math.MaxFloat64},
		},
		{
			name: "min",
			raw:  doc(bson.D{{Key: "improbability", Value: math.SmallestNonzeroFloat64}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: math.SmallestNonzeroFloat64},
		},
		{
			name: "+Inf",
			raw:  doc(bson.D{{Key: "improbability", Value: math.Inf(1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: math.Inf(1)},
		},
		{
			name: "-Inf",
			raw:  doc(bson.D{{Key: "improbability", Value: math.Inf(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: math.Inf(-1)},
		},
		{
			name: "NaN",
			raw:  doc(bson.D{{Key: "improbability", Value: math.NaN()}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: math.NaN()},
		},
		{
			name:    "string",
			raw:     doc(bson.D{{Key: "improbability", Value: "1.5"}}),
			wantErr: "malformed",
		},
		{
			name: "int64",
			raw:  doc(bson.D{{Key: "improbability", Value: int64(1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: 1},
		},
		{
			name: "int32",
			raw:  doc(bson.D{{Key: "improbability", Value: int32(1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Improbability: 1},
		},
		{
			name:    "truncated",
			raw:     doc(bson.D{{Key: "improbability", Value: 1.5}})[:23],
			wantErr: "malformed value: truncated",
		},
		{
			name: "float",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: 1.5}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: 1.5},
		},
		{
			name: "float negative",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: -2.5}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: -2.5},
		},
		{
			name: "float zero",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: 0.0}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: 0.0},
		},
		{
			name: "float rounded",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: 0.1}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: 0.1},
		},
		{
			name: "float max",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: math.MaxFloat32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: math.MaxFloat32},
		},
		{
			name: "float min",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: math.SmallestNonzeroFloat32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: math.SmallestNonzeroFloat32},
		},
		{
			name: "float +Inf",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: math.Inf(1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: float32(math.Inf(1))},
		},
		{
			name: "float -Inf",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: math.Inf(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: float32(math.Inf(-1))},
		},
		{
			name: "float NaN",
			raw:  doc(bson.D{{Key: "raccacoonie_rating", Value: math.NaN()}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieRating: float32(math.NaN())},
		},
		{
			name:    "float overflow",
			raw:     doc(bson.D{{Key: "raccacoonie_rating", Value: 1e39}}),
			wantErr: "float overflow",
		},
		{
			name:    "float negative overflow",
			raw:     doc(bson.D{{Key: "raccacoonie_rating", Value: -1e39}}),
			wantErr: "float overflow",
		},
	}

	runConvertCases(t, cases)

	t.Run("negative zero", func(t *testing.T) {
		raw := doc(bson.D{{Key: "improbability", Value: math.Copysign(0, -1)}})
		got, err := bson2pb.Convert[testpb.EverythingEverywhereAllAtOnce](raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if f := got.GetImprobability(); f != 0 || !math.Signbit(f) {
			t.Errorf("got %v, want -0", f)
		}
	})

	t.Run("float negative zero", func(t *testing.T) {
		raw := doc(bson.D{{Key: "raccacoonie_rating", Value: math.Copysign(0, -1)}})
		got, err := bson2pb.Convert[testpb.EverythingEverywhereAllAtOnce](raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if f := got.GetRaccacoonieRating(); f != 0 || !math.Signbit(float64(f)) {
			t.Errorf("got %v, want -0", f)
		}
	})
}

func TestConvertNested(t *testing.T) {
	cases := []convertCase{
		{
			name: "simple",
			raw: doc(bson.D{{
				Key: "home_verse", Value: bson.D{
					{Key: "name", Value: "Rock Verse"},
					{Key: "jump_count", Value: 3},
				}},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				HomeVerse: &testpb.Verse{Name: "Rock Verse", JumpCount: 3},
			},
		},
		{
			name: "empty",
			raw:  doc(bson.D{{Key: "home_verse", Value: bson.D{}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{}},
		},
		{
			name: "length needs 2 bytes",
			raw: doc(bson.D{
				{Key: "alter_ego", Value: "Evelyn"},
				{Key: "home_verse", Value: bson.D{{Key: "name", Value: strings.Repeat("a", 200)}}},
				{Key: "be_kind", Value: true},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AlterEgo:  "Evelyn",
				HomeVerse: &testpb.Verse{Name: strings.Repeat("a", 200)},
				BeKind:    true,
			},
		},
		{
			name: "three levels",
			raw: doc(bson.D{{Key: "home_verse", Value: bson.D{
				{Key: "name", Value: "Rock Verse"},
				{Key: "next_verse", Value: bson.D{
					{Key: "name", Value: strings.Repeat("b", 200)},
					{Key: "next_verse", Value: bson.D{{Key: "jump_count", Value: 3}}},
					{Key: "jump_count", Value: 2},
				}},
				{Key: "jump_count", Value: 1},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{
				Name:      "Rock Verse",
				JumpCount: 1,
				NextVerse: &testpb.Verse{
					Name:      strings.Repeat("b", 200),
					JumpCount: 2,
					NextVerse: &testpb.Verse{JumpCount: 3},
				},
			}},
		},
		{
			name: "empty innermost",
			raw: doc(bson.D{{Key: "home_verse", Value: bson.D{
				{Key: "next_verse", Value: bson.D{{Key: "next_verse", Value: bson.D{}}}},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{
				NextVerse: &testpb.Verse{NextVerse: &testpb.Verse{}},
			}},
		},
		{
			name:    "error two levels down",
			raw:     doc(bson.D{{Key: "home_verse", Value: bson.D{{Key: "next_verse", Value: bson.D{{Key: "jump_count", Value: "3"}}}}}}),
			wantErr: `field "home_verse": field "next_verse": field "jump_count"`,
		},

		{
			name:    "wrong type",
			raw:     doc(bson.D{{Key: "home_verse", Value: "Rock Verse"}}),
			wantErr: "want document",
		},
		{
			name: "wrong type in sub-document",
			raw: doc(bson.D{{
				Key: "home_verse", Value: bson.D{
					{Key: "name", Value: "Rock Verse"},
					{Key: "jump_count", Value: "3"},
				}},
			}),
			wantErr: `field "home_verse": field "jump_count"`,
		},
	}

	runConvertCases(t, cases)
}

func TestConvertBytes(t *testing.T) {
	uuid := []byte{0x9b, 0x2c, 0x3e, 0x41, 0x7a, 0x55, 0x4c, 0x1d, 0x8f, 0x02, 0x6e, 0xb3, 0x90, 0x11, 0xc4, 0x5a}

	cases := []convertCase{
		{
			name: "simple",
			raw:  doc(bson.D{{Key: "googly_eye_pixels", Value: []byte("abc")}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyePixels: []byte("abc")},
		},
		{
			name: "empty",
			raw:  doc(bson.D{{Key: "googly_eye_pixels", Value: []byte{}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyePixels: []byte{}},
		},
		{
			name: "non-utf8",
			raw:  doc(bson.D{{Key: "googly_eye_pixels", Value: []byte("\xff\xfe")}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyePixels: []byte("\xff\xfe")},
		},
		{
			name: "uuid-subtype",
			raw:  doc(bson.D{{Key: "googly_eye_pixels", Value: bson.Binary{Subtype: 0x04, Data: uuid}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyePixels: uuid},
		},
		{
			name: "old-binary",
			raw:  doc(bson.D{{Key: "googly_eye_pixels", Value: bson.Binary{Subtype: 0x02, Data: uuid}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyePixels: uuid},
		},
		{
			name:    "wrong type",
			raw:     doc(bson.D{{Key: "googly_eye_pixels", Value: "alice"}}),
			wantErr: "want binary",
		},
		{
			name:    "corrupt old binary",
			raw:     badOldBinary(),
			wantErr: "invalid binary",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertEnum(t *testing.T) {
	cases := []convertCase{
		{
			name: "simple",
			raw:  doc(bson.D{{Key: "mood", Value: int32(testpb.Mood_MOOD_KIND)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood_MOOD_KIND},
		},
		{
			name: "zero",
			raw:  doc(bson.D{{Key: "mood", Value: int32(0)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "negative",
			raw:  doc(bson.D{{Key: "mood", Value: int32(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood_MOOD_BAGEL},
		},
		{
			name: "undeclared value",
			raw:  doc(bson.D{{Key: "mood", Value: int32(42)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood(42)},
		},
		{
			name: "string value",
			raw:  doc(bson.D{{Key: "mood", Value: "MOOD_KIND"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood_MOOD_KIND},
		},
		{
			name: "int64 value",
			raw:  doc(bson.D{{Key: "mood", Value: int64(1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood_MOOD_NIHILISTIC},
		},
		{
			name: "int64 negative value",
			raw:  doc(bson.D{{Key: "mood", Value: int64(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood_MOOD_BAGEL},
		},
		{
			name:    "int64 value overflow",
			raw:     doc(bson.D{{Key: "mood", Value: int64(math.MaxInt32 + 1)}}),
			wantErr: "int overflow",
		},
		{
			name: "string zero",
			raw:  doc(bson.D{{Key: "mood", Value: "MOOD_UNSPECIFIED"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "string negative",
			raw:  doc(bson.D{{Key: "mood", Value: "MOOD_BAGEL"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Mood: testpb.Mood_MOOD_BAGEL},
		},
		{
			name:    "unknown name",
			raw:     doc(bson.D{{Key: "mood", Value: "MOOD_NOPE"}}),
			wantErr: "unknown enum name",
		},
		{
			name:    "wrong case",
			raw:     doc(bson.D{{Key: "mood", Value: "mood_kind"}}),
			wantErr: "unknown enum name",
		},
		{
			name:    "empty string",
			raw:     doc(bson.D{{Key: "mood", Value: ""}}),
			wantErr: "unknown enum name",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertRepeated(t *testing.T) {
	cases := []convertCase{
		{
			name: "ints",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{3, 1, 2}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{FannyPackHits: []int32{3, 1, 2}},
		},
		{
			name: "ints keep zeros",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{0, 7, 0}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{FannyPackHits: []int32{0, 7, 0}},
		},
		{
			name: "negative ints",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{-1, math.MinInt32}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{FannyPackHits: []int32{-1, math.MinInt32}},
		},
		{
			name: "single element",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{42}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{FannyPackHits: []int32{42}},
		},
		{
			name: "empty array",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "strings keep empty",
			raw:  doc(bson.D{{Key: "other_lives", Value: bson.A{"chef", "", "opera singer"}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{OtherLives: []string{"chef", "", "opera singer"}},
		},
		{
			name: "messages keep empty",
			raw: doc(bson.D{{Key: "multiverse", Value: bson.A{
				bson.D{{Key: "name", Value: "Rock Verse"}, {Key: "jump_count", Value: 3}},
				bson.D{},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Multiverse: []*testpb.Verse{
				{Name: "Rock Verse", JumpCount: 3},
				{},
			}},
		},
		{
			name: "large messages",
			raw: doc(bson.D{
				{Key: "alter_ego", Value: "Evelyn"},
				{Key: "multiverse", Value: bson.A{
					bson.D{{Key: "name", Value: strings.Repeat("a", 200)}},
					bson.D{{Key: "name", Value: "small"}},
					bson.D{{Key: "name", Value: strings.Repeat("c", 300)}},
				}},
				{Key: "be_kind", Value: true},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AlterEgo: "Evelyn",
				Multiverse: []*testpb.Verse{
					{Name: strings.Repeat("a", 200)},
					{Name: "small"},
					{Name: strings.Repeat("c", 300)},
				},
				BeKind: true,
			},
		},
		{
			name: "all three together",
			raw: doc(bson.D{
				{Key: "fanny_pack_hits", Value: bson.A{1, 2}},
				{Key: "other_lives", Value: bson.A{"chef"}},
				{Key: "multiverse", Value: bson.A{bson.D{{Key: "name", Value: "Hot Dog Verse"}}}},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				FannyPackHits: []int32{1, 2},
				OtherLives:    []string{"chef"},
				Multiverse:    []*testpb.Verse{{Name: "Hot Dog Verse"}},
			},
		},
		{
			name:    "not an array",
			raw:     doc(bson.D{{Key: "fanny_pack_hits", Value: 1}}),
			wantErr: "want array",
		},
		{
			name:    "document instead of array",
			raw:     doc(bson.D{{Key: "fanny_pack_hits", Value: bson.D{{Key: "0", Value: 1}}}}),
			wantErr: "want array",
		},
		{
			name:    "wrong element type",
			raw:     doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{1, "2"}}}),
			wantErr: `field "fanny_pack_hits": element 1`,
		},
		{
			name: "int64 element",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{int64(1), int32(2)}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{FannyPackHits: []int32{1, 2}},
		},
		{
			name:    "int64 element overflow",
			raw:     doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{int64(math.MaxInt32 + 1)}}}),
			wantErr: "int overflow",
		},
		{
			name:    "invalid utf8 element",
			raw:     doc(bson.D{{Key: "other_lives", Value: bson.A{"chef", "Al\xffce"}}}),
			wantErr: `field "other_lives": element 1: invalid utf8`,
		},
		{
			name:    "non-document message element",
			raw:     doc(bson.D{{Key: "multiverse", Value: bson.A{bson.D{}, "Rock Verse"}}}),
			wantErr: `field "multiverse": element 1: malformed value: want document`,
		},
		{
			name: "wrong type inside message element",
			raw: doc(bson.D{{Key: "multiverse", Value: bson.A{
				bson.D{{Key: "jump_count", Value: "3"}},
			}}}),
			wantErr: `field "multiverse": element 0: field "jump_count"`,
		},
	}

	runConvertCases(t, cases)
}

func TestConvertMap(t *testing.T) {
	cases := []convertCase{
		{
			name: "simple",
			raw: doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{
				{Key: "auditor of the year", Value: 2},
				{Key: "bowling", Value: 1},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				DeirdreTrophies: map[string]int32{"auditor of the year": 2, "bowling": 1},
			},
		},
		{
			name: "zero value kept",
			raw:  doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{{Key: "bowling", Value: 0}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				DeirdreTrophies: map[string]int32{"bowling": 0},
			},
		},
		{
			name: "empty map",
			raw:  doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "empty key",
			raw:  doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{{Key: "", Value: 3}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				DeirdreTrophies: map[string]int32{"": 3},
			},
		},
		{
			name: "negative values",
			raw: doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{
				{Key: "rock", Value: -1},
				{Key: "pinky", Value: math.MinInt32},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				DeirdreTrophies: map[string]int32{"rock": -1, "pinky": math.MinInt32},
			},
		},
		{
			name: "duplicate keys last wins",
			raw: doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{
				{Key: "bowling", Value: 1},
				{Key: "bowling", Value: 5},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				DeirdreTrophies: map[string]int32{"bowling": 5},
			},
		},
		{
			name: "with other fields",
			raw: doc(bson.D{
				{Key: "alter_ego", Value: "Deirdre"},
				{Key: "deirdre_trophies", Value: bson.D{{Key: "bowling", Value: 1}}},
				{Key: "be_kind", Value: true},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AlterEgo:        "Deirdre",
				DeirdreTrophies: map[string]int32{"bowling": 1},
				BeKind:          true,
			},
		},
		{
			name: "int32 key",
			raw: doc(bson.D{{Key: "verse_index", Value: bson.D{
				{Key: "7", Value: "Rock Verse"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				VerseIndex: map[int32]string{7: "Rock Verse"},
			},
		},
		{
			name: "message value",
			raw: doc(bson.D{{Key: "roads_not_taken", Value: bson.D{
				{Key: "left_with_waymond", Value: bson.D{{Key: "name", Value: "Laundromat Verse"}}},
				{Key: "stayed_in_china", Value: bson.D{{Key: "name", Value: "Movie Star Verse"}}},
				{Key: "learned_hibachi", Value: bson.D{}},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				RoadsNotTaken: map[string]*testpb.Verse{
					"left_with_waymond": {Name: "Laundromat Verse"},
					"stayed_in_china":   {Name: "Movie Star Verse"},
					"learned_hibachi":   {},
				},
			},
		},
		{
			name:    "not a document",
			raw:     doc(bson.D{{Key: "deirdre_trophies", Value: 1}}),
			wantErr: "want map",
		},
		{
			name:    "array instead of document",
			raw:     doc(bson.D{{Key: "deirdre_trophies", Value: bson.A{1, 2}}}),
			wantErr: "want map",
		},
		{
			name:    "wrong value type",
			raw:     doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{{Key: "bowling", Value: "one"}}}}),
			wantErr: "want int32",
		},
		{
			name: "int64 value",
			raw:  doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{{Key: "bowling", Value: int64(1)}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{DeirdreTrophies: map[string]int32{"bowling": 1}},
		},
		{
			name:    "int64 value overflow",
			raw:     doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{{Key: "bowling", Value: int64(math.MaxInt32 + 1)}}}}),
			wantErr: "int overflow",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertOneOf(t *testing.T) {
	cases := []convertCase{
		{
			name: "string member",
			raw:  doc(bson.D{{Key: "absurd_act", Value: "eat chapstick"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_AbsurdAct{
					AbsurdAct: "eat chapstick",
				},
			},
		},
		{
			name: "int32 member",
			raw:  doc(bson.D{{Key: "paper_cuts", Value: 3}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_PaperCuts{
					PaperCuts: 3,
				},
			},
		},
		{
			name: "Message member",
			raw: doc(bson.D{{Key: "jump_target", Value: bson.D{
				{Key: "name", Value: "Rock Verse"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_JumpTarget{
					JumpTarget: &testpb.Verse{Name: "Rock Verse"},
				},
			},
		},
		{
			name: "oneof message type used only in oneof",
			raw: doc(bson.D{{Key: "rock_form", Value: bson.D{
				{Key: "name", Value: "x"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_RockForm{
					RockForm: &testpb.Rock{Name: "x"},
				},
			},
		},
	}

	runConvertCases(t, cases)
}

func TestConvertOptional(t *testing.T) {
	cases := []convertCase{
		{
			name: "int32",
			raw:  doc(bson.D{{Key: "rocks_in_silence", Value: 32}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RocksInSilence: new(int32(32))},
		},
		{
			name: "unset int32",
			raw:  doc(bson.D{}),
			want: &testpb.EverythingEverywhereAllAtOnce{RocksInSilence: nil},
		},
		{
			name: "message",
			raw: doc(bson.D{{Key: "hot_dog_verse", Value: bson.D{
				{Key: "name", Value: "Rock Verse"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				HotDogVerse: &testpb.Verse{Name: "Rock Verse"},
			},
		},
		{
			name: "empty message",
			raw:  doc(bson.D{{Key: "hot_dog_verse", Value: bson.D{}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogVerse: &testpb.Verse{}},
		},
		{
			name: "bytes",
			raw:  doc(bson.D{{Key: "bagel_toppings", Value: bson.Binary{Data: []byte("everything")}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BagelToppings: []byte("everything")},
		},
		{
			name: "empty bytes",
			raw:  doc(bson.D{{Key: "bagel_toppings", Value: bson.Binary{Data: []byte{}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BagelToppings: []byte{}},
		},
	}

	runConvertCases(t, cases)
}

func truncatedRegex() bson.Raw {
	b := doc(bson.D{{Key: "zz", Value: bson.Regex{Pattern: "abc", Options: "i"}}})
	return b[:len(b)-2]
}

func TestConvertRegex(t *testing.T) {
	cases := []convertCase{
		{
			name: "unknown key skipped",
			raw: doc(bson.D{
				{Key: "zz", Value: bson.Regex{Pattern: "^verse-[0-9]+$", Options: "im"}},
				{Key: "alter_ego", Value: "joy"},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "joy"},
		},
		{
			name: "empty pattern and options",
			raw: doc(bson.D{
				{Key: "zz", Value: bson.Regex{}},
				{Key: "alter_ego", Value: "joy"},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "joy"},
		},
		{
			name: "between known fields",
			raw: doc(bson.D{
				{Key: "hot_dog_fingers", Value: int32(10)},
				{Key: "zz", Value: bson.Regex{Pattern: "a.b", Options: "i"}},
				{Key: "be_kind", Value: true},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 10, BeKind: true},
		},
		{
			name: "inside nested message",
			raw: doc(bson.D{{Key: "home_verse", Value: bson.D{
				{Key: "zz", Value: bson.Regex{Pattern: "a", Options: "i"}},
				{Key: "name", Value: "Alpha"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{Name: "Alpha"}},
		},
		{
			name:    "known string field",
			raw:     doc(bson.D{{Key: "alter_ego", Value: bson.Regex{Pattern: "a"}}}),
			wantErr: "want string or ObjectId, got BSON type 0x0b",
		},
		{
			name:    "truncated",
			raw:     truncatedRegex(),
			wantErr: `field "zz": malformed value: truncated`,
		},
	}

	runConvertCases(t, cases)
}

func TestConvertTimestamp(t *testing.T) {
	cases := []convertCase{
		{
			name: "datetime with millis",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(1733650000123)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1733650000, Nanos: 123000000},
			},
		},
		{
			name: "go time.Time",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: time.Date(2022, 3, 25, 18, 0, 0, 0, time.UTC)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: timestamppb.New(time.Date(2022, 3, 25, 18, 0, 0, 0, time.UTC)),
			},
		},
		{
			name: "non-UTC zone is same instant",
			raw: doc(bson.D{{Key: "audit_deadline",
				Value: time.Date(2022, 3, 25, 11, 0, 0, 0, time.FixedZone("PDT", -7*3600))}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: timestamppb.New(time.Date(2022, 3, 25, 18, 0, 0, 0, time.UTC)),
			},
		},
		{
			name: "sub-millisecond dropped by BSON",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: time.Unix(5, 123456789)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 5, Nanos: 123000000},
			},
		},
		{
			name: "epoch is set, not nil",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(0)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AuditDeadline: &timestamppb.Timestamp{}},
		},
		{
			name: "pre-1970 with millis",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(-1500)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: -2, Nanos: 500000000},
			},
		},
		{
			name: "one milli before epoch",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(-1)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: -1, Nanos: 999000000},
			},
		},
		{
			name: "pre-1970 whole second",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(-1000)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: -1},
			},
		},
		{
			name: "max 9999-12-31T23:59:59.999Z",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(253402300799999)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 253402300799, Nanos: 999000000},
			},
		},
		{
			name: "min 0001-01-01T00:00:00Z",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(-62135596800000)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: -62135596800},
			},
		},
		{
			name:    "one milli after max",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(253402300800000)}}),
			wantErr: "after 9999-12-31",
		},
		{
			name:    "one milli before min",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: bson.DateTime(-62135596800001)}}),
			wantErr: "before 0001-01-01",
		},
		{
			name: "document form still works",
			raw: doc(bson.D{{Key: "audit_deadline", Value: bson.D{
				{Key: "seconds", Value: int64(5)},
				{Key: "nanos", Value: int32(7)},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 5, Nanos: 7},
			},
		},
		{
			name: "duplicate key datetime replaces",
			raw: doc(bson.D{
				{Key: "audit_deadline", Value: bson.D{{Key: "seconds", Value: int64(99)}}},
				{Key: "audit_deadline", Value: bson.DateTime(1500)},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1, Nanos: 500000000},
			},
		},
		{
			name:    "int64 is not a date",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: int64(1733650000123)}}),
			wantErr: "want document, got BSON type 0x12",
		},
		{
			name: "string date",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1648231200, Nanos: 0},
			},
		},
		{
			name:    "datetime into non-timestamp message",
			raw:     doc(bson.D{{Key: "home_verse", Value: bson.DateTime(1500)}}),
			wantErr: "want document, got BSON type 0x09",
		},
		{
			name: "repeated",
			raw: doc(bson.D{{Key: "missed_deadlines", Value: bson.A{
				bson.DateTime(1500),
				bson.DateTime(-1500),
				bson.D{{Key: "seconds", Value: int64(7)}},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				MissedDeadlines: []*timestamppb.Timestamp{
					{Seconds: 1, Nanos: 500000000},
					{Seconds: -2, Nanos: 500000000},
					{Seconds: 7},
				},
			},
		},
		{
			name: "map values each get their own",
			raw: doc(bson.D{{Key: "verse_jumped_at", Value: bson.D{
				{Key: "alpha", Value: bson.DateTime(1500)},
				{Key: "raccacoonie", Value: bson.DateTime(-1500)},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				VerseJumpedAt: map[string]*timestamppb.Timestamp{
					"alpha":       {Seconds: 1, Nanos: 500000000},
					"raccacoonie": {Seconds: -2, Nanos: 500000000},
				},
			},
		},
		{
			name: "oneof member",
			raw:  doc(bson.D{{Key: "jump_moment", Value: bson.DateTime(1500)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_JumpMoment{
					JumpMoment: &timestamppb.Timestamp{Seconds: 1, Nanos: 500000000},
				},
			},
		},
		{
			name: "string with positive offset",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T23:30:00+05:30"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1648231200},
			},
		},
		{
			name: "string with negative offset and fraction",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T11:00:00.123456789-07:00"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1648231200, Nanos: 123456789},
			},
		},
		{
			name: "string 1 fractional digit",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00.5Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1648231200, Nanos: 500000000},
			},
		},
		{
			name: "string 9 fractional digits",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00.123456789Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 1648231200, Nanos: 123456789},
			},
		},
		{
			name:    "string 10 fractional digits",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00.1234567891Z"}}),
			wantErr: "more than 9 fractional-second digits",
		},
		{
			name:    "string 10 fractional digits with offset",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00.1234567891+02:00"}}),
			wantErr: "more than 9 fractional-second digits",
		},
		{
			name: "string pre-1970 with fraction",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "1969-12-31T23:59:59.5Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: -1, Nanos: 500000000},
			},
		},
		{
			name: "string max",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "9999-12-31T23:59:59.999999999Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: 253402300799, Nanos: 999999999},
			},
		},
		{
			name: "string min",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: "0001-01-01T00:00:00Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				AuditDeadline: &timestamppb.Timestamp{Seconds: -62135596800},
			},
		},
		{
			name:    "string year 0000",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "0000-12-31T23:59:59Z"}}),
			wantErr: "before 0001-01-01",
		},
		{
			name:    "string offset pushes past max",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "9999-12-31T23:59:59-00:01"}}),
			wantErr: "after 9999-12-31",
		},
		{
			name:    "string junk",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "not a date"}}),
			wantErr: "malformed RFC3339 timestamp",
		},
		{
			name:    "string date only",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25"}}),
			wantErr: "malformed RFC3339 timestamp",
		},
		{
			name:    "string missing zone",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00"}}),
			wantErr: "malformed RFC3339 timestamp",
		},
		{
			name:    "string lowercase z",
			raw:     doc(bson.D{{Key: "audit_deadline", Value: "2022-03-25T18:00:00z"}}),
			wantErr: "malformed RFC3339 timestamp",
		},
		{
			name:    "string into non-timestamp message",
			raw:     doc(bson.D{{Key: "home_verse", Value: "2022-03-25T18:00:00Z"}}),
			wantErr: "want document, got BSON type 0x02",
		},
		{
			name: "repeated mixes string, datetime and document",
			raw: doc(bson.D{{Key: "missed_deadlines", Value: bson.A{
				"2022-03-25T18:00:00Z",
				bson.DateTime(1500),
				bson.D{{Key: "seconds", Value: int64(7)}},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				MissedDeadlines: []*timestamppb.Timestamp{
					{Seconds: 1648231200},
					{Seconds: 1, Nanos: 500000000},
					{Seconds: 7},
				},
			},
		},
		{
			name:    "repeated null element",
			raw:     doc(bson.D{{Key: "missed_deadlines", Value: bson.A{bson.DateTime(1500), nil}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name:    "repeated int32 element",
			raw:     doc(bson.D{{Key: "missed_deadlines", Value: bson.A{int32(5)}}}),
			wantErr: "want document, got BSON type 0x10",
		},
		{
			name: "map string value",
			raw: doc(bson.D{{Key: "verse_jumped_at", Value: bson.D{
				{Key: "alpha", Value: "2022-03-25T18:00:00Z"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				VerseJumpedAt: map[string]*timestamppb.Timestamp{
					"alpha": {Seconds: 1648231200},
				},
			},
		},
		{
			name:    "map null value",
			raw:     doc(bson.D{{Key: "verse_jumped_at", Value: bson.D{{Key: "alpha", Value: nil}}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name: "oneof string member",
			raw:  doc(bson.D{{Key: "jump_moment", Value: "2022-03-25T18:00:00Z"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_JumpMoment{
					JumpMoment: &timestamppb.Timestamp{Seconds: 1648231200},
				},
			},
		},
	}

	runConvertCases(t, cases)
}

func TestConvertNull(t *testing.T) {
	cases := []convertCase{
		{
			name: "scalar",
			raw:  doc(bson.D{{Key: "hot_dog_fingers", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "null does not clear earlier value",
			raw: doc(bson.D{
				{Key: "hot_dog_fingers", Value: 3},
				{Key: "hot_dog_fingers", Value: nil},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 3},
		},
		{
			name: "value after null",
			raw: doc(bson.D{
				{Key: "hot_dog_fingers", Value: nil},
				{Key: "hot_dog_fingers", Value: 3},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 3},
		},
		{
			name: "unknown field",
			raw:  doc(bson.D{{Key: "zz", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "optional int32 stays unset",
			raw:  doc(bson.D{{Key: "rocks_in_silence", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RocksInSilence: nil},
		},
		{
			name: "optional message stays unset",
			raw:  doc(bson.D{{Key: "hot_dog_verse", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogVerse: nil},
		},
		{
			name: "optional bytes stays unset",
			raw:  doc(bson.D{{Key: "bagel_toppings", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BagelToppings: nil},
		},
		{
			name: "message",
			raw:  doc(bson.D{{Key: "home_verse", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: nil},
		},
		{
			name: "field inside nested message",
			raw:  doc(bson.D{{Key: "home_verse", Value: bson.D{{Key: "name", Value: nil}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{}},
		},
		{
			name: "timestamp",
			raw:  doc(bson.D{{Key: "audit_deadline", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AuditDeadline: nil},
		},
		{
			name: "repeated",
			raw:  doc(bson.D{{Key: "fanny_pack_hits", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "map",
			raw:  doc(bson.D{{Key: "deirdre_trophies", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "oneof scalar member",
			raw:  doc(bson.D{{Key: "absurd_act", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{JumpTrigger: nil},
		},
		{
			name: "oneof message member",
			raw:  doc(bson.D{{Key: "jump_target", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{JumpTrigger: nil},
		},
		{
			name: "oneof null does not clear other member",
			raw: doc(bson.D{
				{Key: "paper_cuts", Value: 3},
				{Key: "absurd_act", Value: nil},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_PaperCuts{PaperCuts: 3},
			},
		},
		{
			name:    "null scalar element in array",
			raw:     doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{1, nil, 3}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name:    "null first element in array",
			raw:     doc(bson.D{{Key: "fanny_pack_hits", Value: bson.A{nil}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name:    "null message element in array",
			raw:     doc(bson.D{{Key: "multiverse", Value: bson.A{nil}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name:    "null timestamp element in array",
			raw:     doc(bson.D{{Key: "missed_deadlines", Value: bson.A{nil}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name:    "null scalar map value",
			raw:     doc(bson.D{{Key: "deirdre_trophies", Value: bson.D{{Key: "k", Value: nil}}}}),
			wantErr: "got BSON type 0x0a",
		},
		{
			name:    "null message map value",
			raw:     doc(bson.D{{Key: "roads_not_taken", Value: bson.D{{Key: "k", Value: nil}}}}),
			wantErr: "got BSON type 0x0a",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertObjectID(t *testing.T) {
	oid, err := bson.ObjectIDFromHex("650fa1c2e4b0a1b2c3d4e5f6")
	if err != nil {
		t.Fatal(err)
	}
	hex := oid.Hex()

	cases := []convertCase{
		{
			name: "string",
			raw:  doc(bson.D{{Key: "alter_ego", Value: oid}}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: hex},
		},
		{
			name: "bytes",
			raw:  doc(bson.D{{Key: "googly_eye_pixels", Value: oid}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyEyePixels: oid[:]},
		},
		{
			name: "optional bytes",
			raw:  doc(bson.D{{Key: "bagel_toppings", Value: oid}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BagelToppings: oid[:]},
		},
		{
			name: "repeated string mixed with strings",
			raw:  doc(bson.D{{Key: "other_lives", Value: bson.A{oid, "chef"}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{OtherLives: []string{hex, "chef"}},
		},
		{
			name: "map value",
			raw:  doc(bson.D{{Key: "verse_index", Value: bson.D{{Key: "7", Value: oid}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseIndex: map[int32]string{7: hex}},
		},
		{
			name: "oneof",
			raw:  doc(bson.D{{Key: "absurd_act", Value: oid}}),
			want: &testpb.EverythingEverywhereAllAtOnce{
				JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_AbsurdAct{AbsurdAct: hex},
			},
		},
		{
			name: "nested message field",
			raw:  doc(bson.D{{Key: "home_verse", Value: bson.D{{Key: "name", Value: oid}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{Name: hex}},
		},
		{
			name:    "numeric field rejects",
			raw:     doc(bson.D{{Key: "hot_dog_fingers", Value: oid}}),
			wantErr: "got BSON type 0x07",
		},
	}

	runConvertCases(t, cases)
}

func TestConvertObjectIDBytesCopied(t *testing.T) {
	oid, err := bson.ObjectIDFromHex("650fa1c2e4b0a1b2c3d4e5f6")
	if err != nil {
		t.Fatal(err)
	}
	raw := doc(bson.D{{Key: "googly_eye_pixels", Value: oid}})

	got, err := bson2pb.Convert[testpb.EverythingEverywhereAllAtOnce](raw)
	if err != nil {
		t.Fatal(err)
	}

	// last ObjectId byte sits just before the doc terminator
	raw[len(raw)-2] ^= 0xFF

	if string(got.GooglyEyePixels) != string(oid[:]) {
		t.Fatalf("result aliases input: got %x, want %x", got.GooglyEyePixels, oid[:])
	}
}

func TestConvertWrappers(t *testing.T) {
	cases := []convertCase{
		{
			name: "string",
			raw:  doc(bson.D{{Key: "googly_motto", Value: "be kind"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyMotto: wrapperspb.String("be kind")},
		},
		{
			name: "empty string is set",
			raw:  doc(bson.D{{Key: "googly_motto", Value: ""}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyMotto: wrapperspb.String("")},
		},
		{
			name: "null is not set",
			raw:  doc(bson.D{{Key: "googly_motto", Value: nil}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "document form",
			raw:  doc(bson.D{{Key: "googly_motto", Value: bson.D{{Key: "value", Value: "be kind"}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{GooglyMotto: wrapperspb.String("be kind")},
		},
		{
			name:    "string wrong type",
			raw:     doc(bson.D{{Key: "googly_motto", Value: int32(1)}}),
			wantErr: `field "googly_motto": malformed`,
		},
		{
			name: "bool",
			raw:  doc(bson.D{{Key: "is_jumping", Value: false}}),
			want: &testpb.EverythingEverywhereAllAtOnce{IsJumping: wrapperspb.Bool(false)},
		},
		{
			name: "int32",
			raw:  doc(bson.D{{Key: "raccacoonie_count", Value: int32(-3)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieCount: wrapperspb.Int32(-3)},
		},
		{
			name: "int32 from int64",
			raw:  doc(bson.D{{Key: "raccacoonie_count", Value: int64(7)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RaccacoonieCount: wrapperspb.Int32(7)},
		},
		{
			name:    "int32 overflow",
			raw:     doc(bson.D{{Key: "raccacoonie_count", Value: int64(math.MaxInt32 + 1)}}),
			wantErr: "int overflow",
		},
		{
			name: "int64",
			raw:  doc(bson.D{{Key: "irs_case_number", Value: int64(math.MaxInt64)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{IrsCaseNumber: wrapperspb.Int64(math.MaxInt64)},
		},
		{
			name: "uint32",
			raw:  doc(bson.D{{Key: "bagel_layers", Value: int64(math.MaxUint32)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{BagelLayers: wrapperspb.UInt32(math.MaxUint32)},
		},
		{
			name:    "uint32 negative",
			raw:     doc(bson.D{{Key: "bagel_layers", Value: int32(-1)}}),
			wantErr: "negative unsigned",
		},
		{
			name: "uint64",
			raw:  doc(bson.D{{Key: "verse_count", Value: int64(42)}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseCount: wrapperspb.UInt64(42)},
		},
		{
			name: "float",
			raw:  doc(bson.D{{Key: "rock_weight", Value: 1.5}}),
			want: &testpb.EverythingEverywhereAllAtOnce{RockWeight: wrapperspb.Float(1.5)},
		},
		{
			name:    "float overflow",
			raw:     doc(bson.D{{Key: "rock_weight", Value: math.MaxFloat64}}),
			wantErr: "float overflow",
		},
		{
			name: "double",
			raw:  doc(bson.D{{Key: "hot_dog_length", Value: 2.25}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogLength: wrapperspb.Double(2.25)},
		},
		{
			name: "bytes",
			raw:  doc(bson.D{{Key: "receipt_scan", Value: bson.Binary{Data: []byte{1, 2}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{ReceiptScan: wrapperspb.Bytes([]byte{1, 2})},
		},
		{
			name: "repeated",
			raw:  doc(bson.D{{Key: "receipts", Value: bson.A{"a", ""}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{Receipts: []*wrapperspb.StringValue{wrapperspb.String("a"), wrapperspb.String("")}},
		},
		{
			name:    "repeated null element",
			raw:     doc(bson.D{{Key: "receipts", Value: bson.A{"a", nil}}}),
			wantErr: `field "receipts": element 1: malformed`,
		},
		{
			name: "map",
			raw:  doc(bson.D{{Key: "verse_debts", Value: bson.D{{Key: "a", Value: int32(1)}, {Key: "b", Value: int64(2)}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{VerseDebts: map[string]*wrapperspb.Int64Value{"a": wrapperspb.Int64(1), "b": wrapperspb.Int64(2)}},
		},
		{
			name: "oneof",
			raw:  doc(bson.D{{Key: "jump_phrase", Value: "hot dog"}}),
			want: &testpb.EverythingEverywhereAllAtOnce{JumpTrigger: &testpb.EverythingEverywhereAllAtOnce_JumpPhrase{JumpPhrase: wrapperspb.String("hot dog")}},
		},
	}

	runConvertCases(t, cases)
}

// rawString returns the bytes of a BSON string value (length prefix + bytes + NUL).
func rawString(s string) []byte {
	v := make([]byte, 4, 4+len(s)+1)
	binary.LittleEndian.PutUint32(v, uint32(len(s)+1))
	v = append(v, s...)
	return append(v, 0)
}

// rawElement assembles a BSON element from a type byte, key and value bytes.
func rawElement(typ byte, key string, val []byte) []byte {
	e := []byte{typ}
	e = append(e, key...)
	e = append(e, 0)
	return append(e, val...)
}

// rawDocument assembles raw elements into a complete BSON document.
func rawDocument(elems ...[]byte) bson.Raw {
	var body []byte
	for _, e := range elems {
		body = append(body, e...)
	}
	out := make([]byte, 4, 4+len(body)+1)
	binary.LittleEndian.PutUint32(out, uint32(4+len(body)+1))
	out = append(out, body...)
	return bson.Raw(append(out, 0))
}

// dbPointerValue returns the value bytes of a BSON DBPointer (0x0C).
func dbPointerValue(ns string) []byte {
	return append(rawString(ns), make([]byte, 12)...)
}

// codeWithScopeValue returns the value bytes of BSON JavaScript code with scope (0x0F),
// with an empty scope document.
func codeWithScopeValue(code string) []byte {
	body := append(rawString(code), rawDocument()...)
	v := make([]byte, 4, 4+len(body))
	binary.LittleEndian.PutUint32(v, uint32(4+len(body)))
	return append(v, body...)
}

func TestConvertDeprecatedTypes(t *testing.T) {
	cases := []convertCase{
		{
			name: "unknown DBPointer skipped",
			raw: doc(bson.D{
				{Key: "zz", Value: bson.DBPointer{DB: "db.collection", Pointer: bson.ObjectID{1}}},
				{Key: "alter_ego", Value: "joy"},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "joy"},
		},
		{
			name: "unknown Symbol skipped",
			raw: doc(bson.D{
				{Key: "zz", Value: bson.Symbol("deprecated")},
				{Key: "alter_ego", Value: "joy"},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "joy"},
		},
		{
			name: "unknown code with scope skipped",
			raw: doc(bson.D{
				{Key: "zz", Value: bson.CodeWithScope{Code: "function() {}", Scope: bson.D{}}},
				{Key: "alter_ego", Value: "joy"},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{AlterEgo: "joy"},
		},
		{
			name: "known string field with DBPointer skipped",
			raw:  doc(bson.D{{Key: "alter_ego", Value: bson.DBPointer{DB: "a.b", Pointer: bson.ObjectID{1}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "known string field with Symbol skipped",
			raw:  doc(bson.D{{Key: "alter_ego", Value: bson.Symbol("x")}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "known string field with code with scope skipped",
			raw:  doc(bson.D{{Key: "alter_ego", Value: bson.CodeWithScope{Code: "x", Scope: bson.D{}}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{},
		},
		{
			name: "between known fields",
			raw: doc(bson.D{
				{Key: "hot_dog_fingers", Value: int32(10)},
				{Key: "zz", Value: bson.Symbol("x")},
				{Key: "be_kind", Value: true},
			}),
			want: &testpb.EverythingEverywhereAllAtOnce{HotDogFingers: 10, BeKind: true},
		},
		{
			name: "inside nested message",
			raw: doc(bson.D{{Key: "home_verse", Value: bson.D{
				{Key: "zz", Value: bson.CodeWithScope{Code: "x", Scope: bson.D{}}},
				{Key: "name", Value: "Alpha"},
			}}}),
			want: &testpb.EverythingEverywhereAllAtOnce{HomeVerse: &testpb.Verse{Name: "Alpha"}},
		},
		{
			name: "truncated DBPointer",
			raw: func() bson.Raw {
				v := dbPointerValue("ns")
				binary.LittleEndian.PutUint32(v, 100) // string claims 100 bytes
				return rawDocument(rawElement(0x0C, "zz", v))
			}(),
			wantErr: `field "zz": malformed value: truncated`,
		},
		{
			name: "truncated code with scope",
			raw: func() bson.Raw {
				v := codeWithScopeValue("x")
				binary.LittleEndian.PutUint32(v, 1000) // total size exceeds document
				return rawDocument(rawElement(0x0F, "zz", v))
			}(),
			wantErr: `field "zz": malformed value: truncated`,
		},
		{
			name: "invalid DBPointer string length",
			raw: func() bson.Raw {
				v := dbPointerValue("ns")
				binary.LittleEndian.PutUint32(v, 0)
				return rawDocument(rawElement(0x0C, "zz", v))
			}(),
			wantErr: `field "zz": malformed value: invalid length`,
		},
		{
			name: "invalid code with scope size",
			raw: func() bson.Raw {
				v := codeWithScopeValue("x")
				binary.LittleEndian.PutUint32(v, 5)
				return rawDocument(rawElement(0x0F, "zz", v))
			}(),
			wantErr: `field "zz": malformed value: invalid length`,
		},
		{
			name: "negative code with scope size",
			raw: func() bson.Raw {
				v := codeWithScopeValue("x")
				binary.LittleEndian.PutUint32(v, 0xFFFFFFFF)
				return rawDocument(rawElement(0x0F, "zz", v))
			}(),
			wantErr: `field "zz": malformed value: invalid length`,
		},
	}

	runConvertCases(t, cases)
}

func TestConvertMalformedDocument(t *testing.T) {
	cases := []convertCase{
		{
			name:    "shorter than length prefix",
			raw:     bson.Raw{0x05, 0x00}, // 2 bytes only: can't hold the length prefix
			wantErr: "bson2pb: malformed document: truncated",
		},
		{
			name:    "declared length below minimum",
			raw:     bson.Raw{0x04, 0x00, 0x00, 0x00, 0x00}, // length prefix 4, min is 5
			wantErr: "bson2pb: malformed document: invalid length",
		},
	}

	runConvertCases(t, cases)
}
