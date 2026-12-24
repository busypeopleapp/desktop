//go:build !darwin

package media

// platform is Windows and Linux: their webviews ask for the camera and the
// microphone themselves, and the app can't read the answer.
type platform struct{}

func (platform) Access(Kind) Access        { return AccessUnknown }
func (platform) OpenSettings(Kind) error   { return ErrUnsupported }
func (platform) AnswerScreenCapture() bool { return true }
