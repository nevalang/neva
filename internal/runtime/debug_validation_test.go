package runtime

import (
	"strings"
	"testing"
)

func TestDebugValidationValidGraphs(t *testing.T) {
	t.Parallel()

	t.Run("direct start to stop", func(t *testing.T) {
		t.Parallel()
		ch := make(chan OrderedMsg)
		prog := Program{
			Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, ch),
			Stop:  NewSingleInport(nil, ch, PortAddr{Path: "out", Port: "stop"}, nil),
		}
		DebugValidation(prog)
	})

	t.Run("single and array ports 1-to-1", func(t *testing.T) {
		t.Parallel()
		startToFan := make(chan OrderedMsg)
		fan0ToJoin0 := make(chan OrderedMsg)
		fan1ToJoin1 := make(chan OrderedMsg)
		joinToStop := make(chan OrderedMsg)

		prog := Program{
			Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, startToFan),
			Stop:  NewSingleInport(nil, joinToStop, PortAddr{Path: "out", Port: "stop"}, nil),
			FuncCalls: []FuncCall{
				{
					Ref: "fan_out",
					IO: IO{
						In: NewInports(map[string]Inport{
							"data": NewInport(nil, NewSingleInport(nil, startToFan, PortAddr{Path: "fan", Port: "data"}, nil)),
						}),
						Out: NewOutports(map[string]Outport{
							"data": NewOutport(nil, NewArrayOutport(nil, PortAddr{Path: "fan", Port: "data"}, nil, []chan<- OrderedMsg{
								fan0ToJoin0,
								fan1ToJoin1,
							})),
						}),
					},
				},
				{
					Ref: "fan_in",
					IO: IO{
						In: NewInports(map[string]Inport{
							"data": NewInport(NewArrayInport(nil, []<-chan OrderedMsg{
								fan0ToJoin0,
								fan1ToJoin1,
							}, PortAddr{Path: "join", Port: "data"}, nil), nil),
						}),
						Out: NewOutports(map[string]Outport{
							"res": NewOutport(NewSingleOutport(nil, PortAddr{Path: "join", Port: "res"}, nil, joinToStop), nil),
						}),
					},
				},
			},
		}

		DebugValidation(prog)
	})
}

func TestDebugValidationDuplicateSenderOnSameChannel(t *testing.T) {
	t.Parallel()

	startCh := make(chan OrderedMsg)
	sharedCh := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, startCh),
		Stop:  NewSingleInport(nil, stopCh, PortAddr{Path: "out", Port: "stop"}, nil),
		FuncCalls: []FuncCall{
			{
				Ref: "sender_a",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(nil, startCh, PortAddr{Path: "a", Port: "in"}, nil)),
					}),
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(nil, PortAddr{Path: "a", Port: "out"}, nil, sharedCh), nil),
					}),
				},
			},
			{
				Ref: "sender_b",
				IO: IO{
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(nil, PortAddr{Path: "b", Port: "out"}, nil, sharedCh), nil),
					}),
				},
			},
			{
				Ref: "consumer",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(nil, sharedCh, PortAddr{Path: "c", Port: "in"}, nil)),
					}),
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(nil, PortAddr{Path: "c", Port: "out"}, nil, stopCh), nil),
					}),
				},
			},
		},
	}

	msg := captureDebugValidationPanic(t, prog)
	assertContainsAll(t, msg,
		"duplicate senders on channel",
		"a:out (sender_a)",
		"b:out (sender_b)",
	)
}

func TestDebugValidationDuplicateReceiverOnSameChannel(t *testing.T) {
	t.Parallel()

	sharedCh := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, sharedCh),
		Stop:  NewSingleInport(nil, stopCh, PortAddr{Path: "out", Port: "stop"}, nil),
		FuncCalls: []FuncCall{
			{
				Ref: "recv_a",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(nil, sharedCh, PortAddr{Path: "a", Port: "in"}, nil)),
					}),
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(nil, PortAddr{Path: "a", Port: "out"}, nil, stopCh), nil),
					}),
				},
			},
			{
				Ref: "recv_b",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(nil, sharedCh, PortAddr{Path: "b", Port: "in"}, nil)),
					}),
				},
			},
		},
	}

	msg := captureDebugValidationPanic(t, prog)
	assertContainsAll(t, msg,
		"duplicate receivers on channel",
		"a:in (recv_a)",
		"b:in (recv_b)",
	)
}

func TestDebugValidationNilChannelsAndPorts(t *testing.T) {
	t.Parallel()

	t.Run("nil start and stop ports", func(t *testing.T) {
		t.Parallel()
		msg := captureDebugValidationPanic(t, Program{})
		assertContainsAll(t, msg, "nil prog.Start outport", "nil prog.Stop inport")
	})

	t.Run("nil channels on boundary and func ports", func(t *testing.T) {
		t.Parallel()
		validCh := make(chan OrderedMsg)
		prog := Program{
			Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, nil),
			Stop:  NewSingleInport(nil, nil, PortAddr{Path: "out", Port: "stop"}, nil),
			FuncCalls: []FuncCall{
				{
					Ref: "node",
					IO: IO{
						In: NewInports(map[string]Inport{
							"single_nil": NewInport(nil, NewSingleInport(nil, nil, PortAddr{Path: "n", Port: "s_in"}, nil)),
							"arr_nil": NewInport(NewArrayInport(nil, []<-chan OrderedMsg{
								validCh,
								nil,
							}, PortAddr{Path: "n", Port: "a_in"}, nil), nil),
						}),
						Out: NewOutports(map[string]Outport{
							"single_nil": NewOutport(NewSingleOutport(nil, PortAddr{Path: "n", Port: "s_out"}, nil, nil), nil),
							"arr_nil": NewOutport(nil, NewArrayOutport(nil, PortAddr{Path: "n", Port: "a_out"}, nil, []chan<- OrderedMsg{
								validCh,
								nil,
							})),
						}),
					},
				},
			},
		}

		msg := captureDebugValidationPanic(t, prog)
		assertContainsAll(t, msg,
			"nil sender channel at in:start (Program)",
			"nil receiver channel at out:stop (Program)",
			"nil receiver channel at n:s_in (node)",
			"nil receiver channel at n:a_in[1] (node)",
			"nil sender channel at n:s_out (node)",
			"nil sender channel at n:a_out[1] (node)",
		)
	})
}

func TestDebugValidationUnconnectedChannels(t *testing.T) {
	t.Parallel()

	startCh := make(chan OrderedMsg)
	stopCh := make(chan OrderedMsg)
	danglingOut := make(chan OrderedMsg)
	danglingIn := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, startCh),
		Stop:  NewSingleInport(nil, stopCh, PortAddr{Path: "out", Port: "stop"}, nil),
		FuncCalls: []FuncCall{
			{
				Ref: "worker",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in":       NewInport(nil, NewSingleInport(nil, startCh, PortAddr{Path: "w", Port: "in"}, nil)),
						"dangling": NewInport(nil, NewSingleInport(nil, danglingIn, PortAddr{Path: "w", Port: "orphan_in"}, nil)),
					}),
					Out: NewOutports(map[string]Outport{
						"out":      NewOutport(NewSingleOutport(nil, PortAddr{Path: "w", Port: "out"}, nil, stopCh), nil),
						"dangling": NewOutport(NewSingleOutport(nil, PortAddr{Path: "w", Port: "orphan_out"}, nil, danglingOut), nil),
					}),
				},
			},
		},
	}

	msg := captureDebugValidationPanic(t, prog)
	assertContainsAll(t, msg,
		"unconnected sender on channel",
		"w:orphan_out (worker) -> ???",
		"unconnected receiver on channel",
		"??? -> w:orphan_in (worker)",
	)
}

func TestDebugValidationDuplicatePortAddresses(t *testing.T) {
	t.Parallel()

	ch1 := make(chan OrderedMsg)
	ch2 := make(chan OrderedMsg)
	ch3 := make(chan OrderedMsg)

	prog := Program{
		Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, ch1),
		Stop:  NewSingleInport(nil, ch3, PortAddr{Path: "out", Port: "stop"}, nil),
		FuncCalls: []FuncCall{
			{
				Ref: "f1",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(nil, ch1, PortAddr{Path: "dup", Port: "in"}, nil)),
					}),
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(nil, PortAddr{Path: "dup", Port: "out"}, nil, ch2), nil),
					}),
				},
			},
			{
				Ref: "f2",
				IO: IO{
					In: NewInports(map[string]Inport{
						"in": NewInport(nil, NewSingleInport(nil, ch2, PortAddr{Path: "dup", Port: "in"}, nil)),
					}),
					Out: NewOutports(map[string]Outport{
						"out": NewOutport(NewSingleOutport(nil, PortAddr{Path: "dup", Port: "out"}, nil, ch3), nil),
					}),
				},
			},
		},
	}

	msg := captureDebugValidationPanic(t, prog)
	assertContainsAll(t, msg,
		"duplicate sender port address dup:out: dup:out (f1), dup:out (f2)",
		"duplicate receiver port address dup:in: dup:in (f1), dup:in (f2)",
	)
}

func TestDebugValidationMalformedPorts(t *testing.T) {
	t.Parallel()

	ch := make(chan OrderedMsg)
	prog := Program{
		Start: NewSingleOutport(nil, PortAddr{Path: "in", Port: "start"}, nil, ch),
		Stop:  NewSingleInport(nil, ch, PortAddr{Path: "out", Port: "stop"}, nil),
		FuncCalls: []FuncCall{
			{
				Ref: "bad",
				IO: IO{
					In: NewInports(map[string]Inport{
						"empty": NewInport(nil, nil),
					}),
					Out: NewOutports(map[string]Outport{
						"empty": NewOutport(nil, nil),
					}),
				},
			},
		},
	}

	msg := captureDebugValidationPanic(t, prog)
	assertContainsAll(t, msg, "inport empty (bad) is empty", "outport empty (bad) is empty")
}

func captureDebugValidationPanic(t *testing.T, prog Program) string {
	t.Helper()

	var panicMsg string
	didPanic := false
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				didPanic = true
				var ok bool
				panicMsg, ok = recovered.(string)
				if !ok {
					t.Fatalf("expected string panic, got %T: %v", recovered, recovered)
				}
			}
		}()
		DebugValidation(prog)
	}()

	if !didPanic {
		t.Fatal("expected DebugValidation to panic, but it returned normally")
	}
	return panicMsg
}

func assertContainsAll(t *testing.T, got string, substrings ...string) {
	t.Helper()

	for _, sub := range substrings {
		if !strings.Contains(got, sub) {
			t.Errorf("expected panic output to contain %q, got:\n%s", sub, got)
		}
	}
}
