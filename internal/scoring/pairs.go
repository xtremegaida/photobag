// Package scoring implements pairwise comparison runs and the
// Bradley–Terry score model that combines every run of a metric.
package scoring

import (
	"math"
	"slices"
)

// NumPairs is n choose 2.
func NumPairs(n int) uint64 {
	if n < 2 {
		return 0
	}
	return uint64(n) * uint64(n-1) / 2
}

// PairAt maps k in [0, NumPairs(n)) to the pair (i, j), i < j, using the
// order (0,1), (0,2), (1,2), (0,3), (1,3), (2,3), ...
func PairAt(k uint64) (i, j int) {
	jj := uint64((1 + math.Sqrt(1+8*float64(k))) / 2)
	for jj*(jj-1)/2 > k {
		jj--
	}
	for (jj+1)*jj/2 <= k {
		jj++
	}
	return int(k - jj*(jj-1)/2), int(jj)
}

// PairIndex is the inverse of PairAt.
func PairIndex(i, j int) uint64 {
	if i > j {
		i, j = j, i
	}
	return uint64(j)*uint64(j-1)/2 + uint64(i)
}

// Perm is a keyed pseudo-random permutation of [0, m): a balanced Feistel
// network over the next even power of two, with cycle-walking back into
// range. It needs O(1) memory, so a run over any number of images can jump
// straight to any position.
type Perm struct {
	m    uint64
	half uint
	mask uint64
	keys [4]uint64
}

// NewPerm creates the permutation of [0, m) for seed.
func NewPerm(m uint64, seed uint64) Perm {
	bits := uint(2)
	for bits < 64 && (uint64(1)<<bits) < m {
		bits += 2
	}
	p := Perm{m: m, half: bits / 2, mask: (uint64(1) << (bits / 2)) - 1}
	s := seed
	for i := range p.keys {
		s += 0x9E3779B97F4A7C15
		p.keys[i] = splitmix(s)
	}
	return p
}

// At returns the permuted value of i (i < m).
func (p Perm) At(i uint64) uint64 {
	x := i
	for {
		x = p.round(x)
		if x < p.m {
			return x
		}
	}
}

func (p Perm) round(x uint64) uint64 {
	l, r := x>>p.half, x&p.mask
	for _, k := range p.keys {
		l, r = r, l^(splitmix(r^k)&p.mask)
	}
	return l<<p.half | r
}

// Index is the inverse of At.
func (p Perm) Index(y uint64) uint64 {
	x := y
	for {
		l, r := x>>p.half, x&p.mask
		for i := len(p.keys) - 1; i >= 0; i-- {
			l, r = r^(splitmix(l^p.keys[i])&p.mask), l
		}
		x = l<<p.half | r
		if x < p.m {
			return x
		}
	}
}

// walk finds a run's next pair whose images are both still in the library.
type walk struct {
	n    int
	seed int64
	perm Perm
	// active reports whether the images at two ordinals are.
	active func(i, j int) (bool, error)
	// all returns the ordinals of every image that is.
	all func() ([]int, error)

	in     []bool   // by ordinal, once all was called
	places []uint64 // the positions of the pairs left, sorted, when they are few
}

func (w *walk) pair(pos int64) (left, right int) {
	i, j := PairAt(w.perm.At(uint64(pos)))
	if Swap(w.seed, uint64(pos)) {
		return j, i
	}
	return i, j
}

// next returns the first such position at or after pos, or total. Usually
// that is pos itself. Once many images have gone, stepping there would take
// as long as the run has pairs (n²/2), so then the pairs left are looked up
// instead of looked for.
func (w *walk) next(pos, total int64) (int64, error) {
	for tries := 0; pos < total && w.in == nil && w.places == nil; pos++ {
		ok, err := w.active(w.pair(pos))
		if err != nil || ok {
			return pos, err
		}
		if tries++; tries < 20 {
			continue
		}
		left, err := w.all()
		if err != nil {
			return pos, err
		}
		// Stepping takes total/pairs tries on average, looking up takes pairs.
		if pairs := NumPairs(len(left)); pairs*pairs <= uint64(total) {
			w.places = make([]uint64, 0, pairs)
			for a, i := range left {
				for _, j := range left[a+1:] {
					w.places = append(w.places, w.perm.Index(PairIndex(i, j)))
				}
			}
			slices.Sort(w.places)
		} else {
			w.in = make([]bool, w.n)
			for _, i := range left {
				w.in[i] = true
			}
		}
	}
	if w.places != nil {
		k, _ := slices.BinarySearch(w.places, uint64(pos))
		if k == len(w.places) {
			return total, nil
		}
		return int64(w.places[k]), nil
	}
	for ; pos < total; pos++ {
		if i, j := w.pair(pos); w.in[i] && w.in[j] {
			return pos, nil
		}
	}
	return total, nil
}

func splitmix(z uint64) uint64 {
	z += 0x9E3779B97F4A7C15
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// Swap reports whether the pair at pos is shown with its images swapped
// (right-to-left), to avoid position bias.
func Swap(seed int64, pos uint64) bool {
	return splitmix(uint64(seed)^(pos*0xD6E8FEB86659FD93))&1 == 1
}

// PairForPos returns the ordinal indexes (into the run's image list) of the
// left and right image at position pos.
func PairForPos(seed int64, n int, pos uint64) (left, right int) {
	perm := NewPerm(NumPairs(n), uint64(seed))
	i, j := PairAt(perm.At(pos))
	if Swap(seed, pos) {
		return j, i
	}
	return i, j
}
