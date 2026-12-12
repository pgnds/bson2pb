package bson2pb_test

import (
	"os"
	"testing"

	"github.com/pgnds/bson2pb"
	"github.com/pgnds/bson2pb/testpb"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func BenchmarkConvertFlat(b *testing.B) {
	data, err := os.ReadFile("testdata/bench/flat_bson.json")
	if err != nil {
		b.Skip("benchmark data missing:", err)
	}

	var doc bson.D
	err = bson.UnmarshalExtJSON(data, false, &doc)
	if err != nil {
		b.Fatal(err)
	}

	raw, err := bson.Marshal(doc)
	if err != nil {
		b.Fatal(err)
	}

	b.SetBytes(int64(len(raw)))
	b.ReportAllocs()
	for b.Loop() {
		_, err := bson2pb.Convert[testpb.FlatBson](raw)
		if err != nil {
			b.Fatal(err)
		}
	}
}
