package erref

import "testing"

func TestAStatusSaysWhatItMeans(t *testing.T) {
	for status, want := range map[NtStatus]string{
		STATUS_LOGON_FAILURE: "The attempted logon is invalid. This is either due to a bad username or authentication information.",
		STATUS_NO_MORE_FILES: "{No More Files} No more files were found which match the file specification.",
		0xDEADBEEF:           "",
	} {
		if got := status.Error(); got != want {
			t.Errorf("NtStatus(%#x).Error() = %q, want %q", uint32(status), got, want)
		}
	}
}
