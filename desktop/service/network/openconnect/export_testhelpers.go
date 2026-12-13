package openconnect

// What the NM secret agent's tests need to set up a profile that has
// signed in before. They go through the same cache a sign-in writes.

// RememberPassword stores a password the way a sign-in that worked does.
func (s *Signer) RememberPassword(uuid, password string) { s.cache.storePassword(uuid, password) }

// RememberedPassword is the password stored for a profile, and whether
// there is one.
func (s *Signer) RememberedPassword(uuid string) (string, bool) { return s.cache.password(uuid) }
