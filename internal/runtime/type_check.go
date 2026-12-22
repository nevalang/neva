package runtime

import (
	"fmt"

	"github.com/nevalang/neva/internal/runtime/messages"
)

// MustDecodeReflectType decodes a compiler-emitted std/reflect.Type wire
// message into its native ReflectType form. Malformed compiler output is a
// runtime invariant violation and panics.
func MustDecodeReflectType(msg messages.ListMsg) messages.ReflectType {
	decoded, err := messages.ReflectTypeFromMessage(msg)
	if err != nil {
		panic(fmt.Sprintf("runtime: invalid compiler reflect type descriptor: %v", err))
	}
	return decoded
}

// EnablePortTypeValidation attaches expected Neva port types to every outport
// in prog so that each Send checks the dynamic message against its declared
// port type before delivering it. Ports absent from portTypes default to any
// (still rejecting nil messages).
//
// Must be called before Run or Call starts runtime functions.
func EnablePortTypeValidation(prog Program, portTypes map[PortAddr]messages.ReflectType) {
	anyType := messages.ReflectType{
		Nodes: []messages.ReflectTypeNode{{Kind: messages.ReflectTypeAny}},
	}
	resolve := func(addr PortAddr) *messages.ReflectType {
		if expected, ok := portTypes[addr]; ok {
			copyVal := expected
			return &copyVal
		}
		return &anyType
	}

	if prog.Start != nil {
		prog.Start.expectedType = resolve(prog.Start.addr)
	}

	for i := range prog.FuncCalls {
		for _, outport := range prog.FuncCalls[i].IO.Out.ports {
			if outport.single != nil {
				outport.single.expectedType = resolve(outport.single.addr)
			}
			if outport.array != nil {
				outport.array.expectedType = resolve(outport.array.addr)
			}
		}
	}
}

func validateOutportMsg(addr PortSlotAddr, msg messages.Msg, expected messages.ReflectType) {
	if err := messages.ReflectTypeValidateMsg(msg, expected); err != nil {
		panic(fmt.Sprintf("runtime type mismatch on port %s: %v", formatPortSlotAddr(addr), err))
	}
}

func formatPortSlotAddr(addr PortSlotAddr) string {
	if addr.Index != nil {
		return fmt.Sprintf("%s:%s[%d]", addr.Path, addr.Port, *addr.Index)
	}
	return fmt.Sprintf("%s:%s", addr.Path, addr.Port)
}
