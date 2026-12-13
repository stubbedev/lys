package backend

import "errors"

type OverlayLayers[T comparable] [MaxOverlayPlanes]T

type OverlayFlight[T comparable] struct {
	Next, Queued, Shown OverlayLayers[T]
}

func (f *OverlayFlight[T]) DropUnsent(release func(T) error) error {
	var zero T
	var errs []error
	for i, l := range f.Next {
		if l != zero && l != f.Shown[i] && l != f.Queued[i] {
			errs = append(errs, release(l))
		}
	}
	f.Next = f.Shown
	return errors.Join(errs...)
}

func (f *OverlayFlight[T]) Flipped(release func(T) error) error {
	var zero T
	var errs []error
	for i, old := range f.Shown {
		if old != zero && old != f.Queued[i] {
			errs = append(errs, release(old))
		}
	}
	f.Shown = f.Queued
	return errors.Join(errs...)
}

func (f *OverlayFlight[T]) DropSent(release func(T) error) error {
	var zero T
	var errs []error
	for i, shown := range f.Shown {
		if shown != zero {
			errs = append(errs, release(shown))
		}
		if queued := f.Queued[i]; queued != zero && queued != shown {
			errs = append(errs, release(queued))
		}
	}
	*f = OverlayFlight[T]{}
	return errors.Join(errs...)
}
