package clipboard

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var errUnavailable = errors.New("couldn't copy: clipboard unavailable")

var lock sync.Mutex

func WriteString(str string) error {
	lock.Lock()
	defer lock.Unlock()

	return writeString(str)
}

func writeCommand(name, str string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, name)
	cmd.Stdin = strings.NewReader(str)
	if err := cmd.Run(); err != nil {
		return errUnavailable
	}

	return nil
}
