// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package harmony

import (
	"sync"
	"time"
	_ "time/tzdata" // zone rules where the host has none (js/wasm, Windows)

	"github.com/TotallyGamerJet/decaf"
)

// zones caches the time zones Java code has looked up in one VM.
type zones struct {
	mu   sync.Mutex
	locs map[string]*time.Location // nil for IDs that are not zones
}

// knownZones is the set of zoneIDs.
var knownZones = sync.OnceValue(func() map[string]bool {
	m := make(map[string]bool, len(zoneIDs))
	for _, id := range zoneIDs {
		m[id] = true
	}
	return m
})

// zoneName reports whether id could name a zone in the tz database: an
// Area/Location name of letters, digits and _+-, which keeps
// time.LoadLocation from reading anything else.
func zoneName(id string) bool {
	slash := false
	for i := 0; i < len(id); i++ {
		switch c := id[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '_', c == '+', c == '-':
		case c == '/' && i > 0 && i < len(id)-1 && id[i-1] != '/':
			slash = true
		default:
			return false
		}
	}
	return slash
}

// location returns the zone named id, or nil if there is none: one of
// zoneIDs, or any other Area/Location name Go's time package can load
// (from the host's tz database, else the copy built into Go).
func (z *zones) location(id string) *time.Location {
	z.mu.Lock()
	defer z.mu.Unlock()
	if loc, ok := z.locs[id]; ok {
		return loc
	}
	if z.locs == nil {
		z.locs = map[string]*time.Location{}
	}
	var loc *time.Location
	name, alias := zoneAliases[id]
	if !alias {
		name = id
	}
	if alias || knownZones()[id] || zoneName(id) {
		if l, err := time.LoadLocation(name); err == nil {
			loc = l
		}
	}
	z.locs[id] = loc
	return loc
}

// standardOffset returns the offset from UTC of standard time in loc at
// t, in seconds: the offset at t if that is not daylight time, else that
// of the nearest standard period around it.
func standardOffset(t time.Time) int {
	_, off := t.Zone()
	if !t.IsDST() {
		return off
	}
	u := t
	for range 4 {
		end := zoneEnd(u)
		if end.IsZero() {
			break
		}
		u = end
		if !u.IsDST() {
			_, o := u.Zone()
			return o
		}
	}
	u = t
	for range 4 {
		start, _ := u.ZoneBounds()
		if start.IsZero() {
			break
		}
		u = start.Add(-time.Nanosecond)
		if !u.IsDST() {
			_, o := u.Zone()
			return o
		}
	}
	return off - 3600
}

// dstSavings returns the amount daylight time adds to standard time in
// the first daylight period of loc within two years after t, in
// seconds, or 0 if there is none.
func dstSavings(t time.Time) int {
	limit := t.AddDate(2, 0, 0)
	for u := t; u.Before(limit); {
		if u.IsDST() {
			_, off := u.Zone()
			return off - standardOffset(u)
		}
		end := zoneEnd(u)
		if end.IsZero() {
			break
		}
		u = end
	}
	return 0
}

// zoneEnd returns when the zone period of t ends, or the zero time if
// it never does. Past the last transition a zone lists, Go's time
// package (1.26) ends a period at the end of each year, and at the end of
// a leap year it reports an end a day early that times after it still
// report; zoneEnd moves such ends to the end of the year.
func zoneEnd(t time.Time) time.Time {
	_, end := t.ZoneBounds()
	if end.IsZero() || end.After(t) {
		return end
	}
	if e := end.Add(24 * time.Hour); e.After(t) {
		return e
	}
	return t.Add(24 * time.Hour)
}

// sameRules reports whether two zones have the same offsets and
// daylight time at every time from 1800 until 2100: whether they are the
// same zone under two names (links, in the tz database).
func sameRules(x, y *time.Location) bool {
	u := time.Date(1800, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	for u.Before(end) {
		a, b := u.In(x), u.In(y)
		_, ao := a.Zone()
		_, bo := b.Zone()
		if ao != bo || a.IsDST() != b.IsDST() {
			return false
		}
		// Go to the next time either zone may change.
		ae, be := zoneEnd(a), zoneEnd(b)
		switch {
		case ae.IsZero() && be.IsZero():
			return true
		case ae.IsZero() || (!be.IsZero() && be.Before(ae)):
			u = be
		default:
			u = ae
		}
	}
	return true
}

// registerZones provides the natives of ZoneInfo, the TimeZone of zones
// from the tz database. Each takes the zone's ID; times are milliseconds
// since the epoch and offsets milliseconds.
func (l *library) registerZones(reg func(class, name, desc string, fn decaf.NativeFunc)) {
	const zi = "org/apache/harmony/luni/internal/util/ZoneInfo"
	at := func(t *decaf.Thread, a []decaf.Value) (time.Time, bool) {
		loc := l.zones.location(t.VM().GoString(a[0].Ref()))
		if loc == nil {
			return time.Time{}, false
		}
		return time.UnixMilli(a[1].Long()).In(loc), true
	}
	reg(zi, "ids", "()[Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return newStrings(t, zoneIDs[:])
	})
	reg(zi, "known", "(Ljava/lang/String;)Z", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		return decaf.Bool(l.zones.location(t.VM().GoString(a[0].Ref())) != nil), nil
	})
	reg(zi, "offset", "(Ljava/lang/String;J)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		u, ok := at(t, a)
		if !ok {
			return decaf.Int(0), nil
		}
		_, off := u.Zone()
		return decaf.Int(int32(off * 1000)), nil
	})
	reg(zi, "rawOffset", "(Ljava/lang/String;J)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		u, ok := at(t, a)
		if !ok {
			return decaf.Int(0), nil
		}
		return decaf.Int(int32(standardOffset(u) * 1000)), nil
	})
	reg(zi, "daylight", "(Ljava/lang/String;J)Z", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		u, ok := at(t, a)
		return decaf.Bool(ok && u.IsDST()), nil
	})
	reg(zi, "savings", "(Ljava/lang/String;J)I", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		u, ok := at(t, a)
		if !ok {
			return decaf.Int(0), nil
		}
		return decaf.Int(int32(dstSavings(u) * 1000)), nil
	})
	// sameRules(a, b): whether two zones have had the same offsets.
	reg(zi, "sameRules", "(Ljava/lang/String;Ljava/lang/String;)Z", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		vm := t.VM()
		x := l.zones.location(vm.GoString(a[0].Ref()))
		y := l.zones.location(vm.GoString(a[1].Ref()))
		return decaf.Bool(x != nil && y != nil && sameRules(x, y)), nil
	})
	// names(id): the English short and long names of standard and
	// daylight time, null for those there are none of; null if none.
	reg(zi, "names", "(Ljava/lang/String;)[Ljava/lang/String;", func(t *decaf.Thread, a []decaf.Value) (decaf.Value, error) {
		names, ok := zoneNames[t.VM().GoString(a[0].Ref())]
		if !ok {
			return decaf.Value{}, nil
		}
		objs := make([]*decaf.Object, len(names))
		for i, n := range names {
			if n == "" {
				continue
			}
			o, err := t.NewString(n)
			if err != nil {
				return decaf.Value{}, err
			}
			objs[i] = o
		}
		arr, err := newArrayOf(t, "[Ljava/lang/String;", objs)
		return decaf.Ref(arr), err
	})
}
