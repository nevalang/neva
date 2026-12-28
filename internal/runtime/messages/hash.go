// File hash.go implements allocation-free deterministic structural hashing of
// runtime messages for NEVADEBUG=msg_immutability=1 verification.

package messages

import "math"

const (
	fnvOffset64 uint64 = 14695981039346656037
	fnvPrime64  uint64 = 1099511628211
)

// Type tag bytes mixed into structural hashes so distinct message types with
// identical raw encodings cannot collide.
const (
	hashTagNil byte = iota
	hashTagBool
	hashTagInt
	hashTagFloat
	hashTagString
	hashTagBytes
	hashTagList
	hashTagDict
	hashTagStruct
	hashTagUnion
)

// IsComposite reports whether msg is a composite or slice-backed message whose
// Go storage could be mutated if runtime code violates immutability.
func IsComposite(msg Msg) bool {
	switch msg.(type) {
	case ListMsg, DictMsg, StructMsg, UnionMsg, BytesMsg:
		return true
	default:
		return false
	}
}

// Hash computes a deterministic 64-bit structural FNV-1a hash of msg without
// allocating. It traverses typed and untyped containers directly and combines
// dictionary entries commutatively so map iteration order does not affect the
// result.
func Hash(msg Msg) uint64 {
	return hashMsg(fnvOffset64, msg)
}

func hashMsg(hash uint64, msg Msg) uint64 {
	if msg == nil {
		return hashByte(hash, hashTagNil)
	}

	switch typed := msg.(type) {
	case BoolMsg:
		return hashBoolValue(hash, typed.v)
	case IntMsg:
		return hashIntValue(hash, typed.v)
	case FloatMsg:
		return hashFloatValue(hash, typed.v)
	case StringMsg:
		return hashStringValue(hash, typed.v)
	case BytesMsg:
		return hashBytes(hashByte(hash, hashTagBytes), typed.v)
	case ListMsg:
		return hashList(hash, typed)
	case DictMsg:
		return hashDict(hash, typed)
	case StructMsg:
		return hashStruct(hash, typed)
	case UnionMsg:
		return hashUnion(hash, typed)
	default:
		panic("unexpected runtime message implementation")
	}
}

func hashBoolValue(hash uint64, value bool) uint64 {
	hash = hashByte(hash, hashTagBool)
	if value {
		return hashByte(hash, 1)
	}
	return hashByte(hash, 0)
}

func hashIntValue(hash uint64, value int64) uint64 {
	hash = hashByte(hash, hashTagInt)
	//nolint:gosec // Bit-pattern reinterpretation of int64 for structural hashing.
	return hashUint64(hash, uint64(value))
}

func hashFloatValue(hash uint64, value float64) uint64 {
	hash = hashByte(hash, hashTagFloat)
	return hashUint64(hash, math.Float64bits(value))
}

func hashStringValue(hash uint64, value string) uint64 {
	hash = hashByte(hash, hashTagString)
	return hashString(hash, value)
}

func hashList(hash uint64, list ListMsg) uint64 {
	hash = hashByte(hash, hashTagList)
	switch typed := list.(type) {
	case untypedListMsg:
		hash = hashUint64(hash, uint64(len(typed.v)))
		for _, elem := range typed.v {
			hash = hashMsg(hash, elem)
		}
	case boolListMsg:
		hash = hashUint64(hash, uint64(len(typed.v)))
		for _, elem := range typed.v {
			hash = hashBoolValue(hash, elem)
		}
	case intListMsg:
		hash = hashUint64(hash, uint64(len(typed.v)))
		for _, elem := range typed.v {
			hash = hashIntValue(hash, elem)
		}
	case floatListMsg:
		hash = hashUint64(hash, uint64(len(typed.v)))
		for _, elem := range typed.v {
			hash = hashFloatValue(hash, elem)
		}
	case stringListMsg:
		hash = hashUint64(hash, uint64(len(typed.v)))
		for _, elem := range typed.v {
			hash = hashStringValue(hash, elem)
		}
	default:
		panic("unexpected runtime list message implementation")
	}
	return hash
}

func hashDict(hash uint64, dict DictMsg) uint64 {
	hash = hashByte(hash, hashTagDict)

	var (
		sum   uint64
		xored uint64
		count uint64
	)

	mix := func(entry uint64) {
		sum += entry
		xored ^= entry
	}

	switch typed := dict.(type) {
	case untypedDictMsg:
		count = uint64(len(typed.v))
		for key, val := range typed.v {
			mix(hashMsg(hashString(fnvOffset64, key), val))
		}
	case boolDictMsg:
		count = uint64(len(typed.v))
		for key, val := range typed.v {
			mix(hashBoolValue(hashString(fnvOffset64, key), val))
		}
	case intDictMsg:
		count = uint64(len(typed.v))
		for key, val := range typed.v {
			mix(hashIntValue(hashString(fnvOffset64, key), val))
		}
	case floatDictMsg:
		count = uint64(len(typed.v))
		for key, val := range typed.v {
			mix(hashFloatValue(hashString(fnvOffset64, key), val))
		}
	case stringDictMsg:
		count = uint64(len(typed.v))
		for key, val := range typed.v {
			mix(hashStringValue(hashString(fnvOffset64, key), val))
		}
	default:
		panic("unexpected runtime dict message implementation")
	}

	hash = hashUint64(hash, count)
	hash = hashUint64(hash, sum)
	return hashUint64(hash, xored)
}

func hashStruct(hash uint64, msg StructMsg) uint64 {
	hash = hashByte(hash, hashTagStruct)
	hash = hashUint64(hash, uint64(len(msg.fields)))
	for i := range msg.fields {
		hash = hashString(hash, msg.fields[i].name)
		hash = hashMsg(hash, msg.fields[i].value)
	}
	return hash
}

func hashUnion(hash uint64, msg UnionMsg) uint64 {
	hash = hashByte(hash, hashTagUnion)
	hash = hashString(hash, msg.tag)
	if msg.data == nil {
		return hashByte(hash, 0)
	}
	hash = hashByte(hash, 1)
	return hashMsg(hash, msg.data)
}

func hashByte(hash uint64, value byte) uint64 {
	hash ^= uint64(value)
	return hash * fnvPrime64
}

func hashUint64(hash, value uint64) uint64 {
	for shift := range 8 {
		hash ^= (value >> (shift * 8)) & 0xff
		hash *= fnvPrime64
	}
	return hash
}

func hashString(hash uint64, value string) uint64 {
	hash = hashUint64(hash, uint64(len(value)))
	for i := range len(value) {
		hash ^= uint64(value[i])
		hash *= fnvPrime64
	}
	return hash
}

func hashBytes(hash uint64, value []byte) uint64 {
	hash = hashUint64(hash, uint64(len(value)))
	for _, elem := range value {
		hash ^= uint64(elem)
		hash *= fnvPrime64
	}
	return hash
}
