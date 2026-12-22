package standin

import (
	"os"
	"time"
)

// Touch is a play that makes the file, to tell the test that the stand-in was called, and goes on.
func Touch(file string) Play {
	return func(call *Call) Then {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			call.Complain("stand-in: " + err.Error() + "\n")
			return Exit(noAnswer)
		}
		return GoOn
	}
}

// Take is a play that takes that long, as a loaded machine, and goes on.
func Take(long time.Duration) Play {
	return func(call *Call) Then {
		call.Sleep(long)
		return GoOn
	}
}

// Fail is a play that complains and ends with the status.
func Fail(complaint string, status int) Play {
	return func(call *Call) Then {
		call.Complain(complaint)
		return Exit(status)
	}
}

// KillTheCaller is a play that kills the process that called the stand-in, and fails.
func KillTheCaller(call *Call) Then {
	if caller, err := os.FindProcess(call.Parent); err == nil {
		_ = caller.Kill()
	}
	return Exit(1)
}
