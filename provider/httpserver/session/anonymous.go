// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"container/list"
	"sync"
	"time"

	"github.com/oddbit-project/blueprint/provider/kv"
)

// maxEmptySessions limits the stored sessions without values. The middleware creates one for each request without a
// valid cookie
const maxEmptySessions = 10000

// evicted replaces a session just before it is deleted, see Store.evict. It is not a valid session in any format
var evicted = []byte{0}

// anonymousSessions has the sessions without an identity that were last used through this Store, in order of use
type anonymousSessions struct {
	m        sync.Mutex
	sessions map[string]*list.Element
	empty    *list.List // of anonymousSession, without values
	used     *list.List // of anonymousSession, with values
	maxEmpty int
	maxUsed  int // negative for no limit
}

type anonymousSession struct {
	id       string
	lastUsed time.Time
	list     *list.List
}

func newAnonymousSessions(maxUsed int) *anonymousSessions {
	if maxUsed == 0 {
		maxUsed = DefaultMaxAnonymousSessions
	}
	return &anonymousSessions{
		sessions: make(map[string]*list.Element),
		empty:    list.New(),
		used:     list.New(),
		maxEmpty: maxEmptySessions,
		maxUsed:  maxUsed,
	}
}

// touch registers the use of a session. If there are too many, it removes and returns the least recently used one
func (a *anonymousSessions) touch(id string, session *SessionData) (anonymousSession, bool) {
	a.m.Lock()
	defer a.m.Unlock()

	entry := anonymousSession{id: id, lastUsed: session.LastAccessed, list: a.used}
	if len(session.Values) == 0 {
		entry.list = a.empty
	}
	limit := a.limit(entry.list)
	if previous := a.remove(id); previous.lastUsed.After(entry.lastUsed) {
		entry, limit = previous, a.limit(previous.list) // a concurrent request saved the session after this one
	}
	if session.HasIdentity() || limit < 0 {
		return anonymousSession{}, false
	}
	a.sessions[id] = entry.list.PushBack(entry)
	if entry.list.Len() <= limit {
		return anonymousSession{}, false
	}
	return a.remove(entry.list.Front().Value.(anonymousSession).id), true
}

func (a *anonymousSessions) limit(sessions *list.List) int {
	if sessions == a.empty {
		return a.maxEmpty
	}
	return a.maxUsed
}

// forget removes a deleted session
func (a *anonymousSessions) forget(id string) {
	a.m.Lock()
	defer a.m.Unlock()
	a.remove(id)
}

func (a *anonymousSessions) remove(id string) anonymousSession {
	element, ok := a.sessions[id]
	if !ok {
		return anonymousSession{}
	}
	entry := element.Value.(anonymousSession)
	entry.list.Remove(element)
	delete(a.sessions, id)
	return entry
}

// limitAnonymous registers the use of a session, and deletes the least recently used one if there are too many
func (s *Store) limitAnonymous(id string, session *SessionData) {
	oldest, ok := s.anonymous.touch(id, session)
	if !ok {
		return
	}
	if err := s.evict(oldest); err != nil && s.logger != nil {
		s.logger.Error(err, "Failed to delete the oldest anonymous session")
	}
}

// evict deletes a session, unless it was used meanwhile, by this Store or by another one with the same backend
func (s *Store) evict(oldest anonymousSession) error {
	swapper, atomic := s.backend.(kv.AtomicSwapper)
	for attempt := 0; attempt < maxUpdateAttempts; attempt++ {
		data, err := s.load(oldest.id)
		if err != nil || data == nil {
			return err
		}
		session, err := s.decode(data)
		if err != nil {
			return err
		}
		if session.HasIdentity() || session.LastAccessed.After(oldest.lastUsed) {
			return nil
		}
		if atomic {
			// there is no compare-and-delete: replace the session if it is unchanged, so other requests stop using it
			swapped, err := swapper.CompareAndSwap(oldest.id, data, evicted, time.Millisecond)
			if err != nil {
				return err
			}
			if !swapped {
				continue
			}
		}
		return s.backend.Delete(oldest.id)
	}
	return ErrSessionConflict
}
