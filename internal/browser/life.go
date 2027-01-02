package browser

import (
	"context"
	"sync"
)

// life ends with Erase everything. Work that carries something of the user's, and could
// bring it back later, runs under it.
type life struct {
	lifeMu sync.Mutex
	ctx    context.Context
	stop   context.CancelFunc
}

func (l *life) now() context.Context {
	l.lifeMu.Lock()
	defer l.lifeMu.Unlock()
	if l.ctx == nil {
		l.ctx, l.stop = context.WithCancel(context.Background())
	}
	return l.ctx
}

// end stops everything begun so far. What begins afterwards has a life of its own.
func (l *life) end() {
	l.lifeMu.Lock()
	defer l.lifeMu.Unlock()
	if l.stop != nil {
		l.stop()
	}
	l.ctx, l.stop = nil, nil
}
