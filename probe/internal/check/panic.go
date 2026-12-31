// SPDX-License-Identifier: AGPL-3.0-only

package check

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// orOnPanic returns the result of run, or fallback if run panics. The probe
// parses input chosen by strangers, and an unrecovered panic in any goroutine
// ends the process and every other check in it. The attrs identify the input
// in the log.
func orOnPanic[T any](fallback T, run func() T, attrs ...any) (result T) {
	defer func() {
		if r := recover(); r != nil {
			attrs = append(attrs, "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
			slog.Error("recovered from a panic during a check", attrs...)
			result = fallback
		}
	}()
	return run()
}
