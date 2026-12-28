package calls

import "hash/fnv"

func (f *Function) print() uint64 {
	h := fnv.New64a()
	for _, part := range [][]token{f.params, f.begins, f.code} {
		for _, t := range part {
			h.Write([]byte{byte(t.cls)})
			h.Write([]byte(t.t))
			h.Write([]byte{0})
		}
	}
	return h.Sum64()
}
