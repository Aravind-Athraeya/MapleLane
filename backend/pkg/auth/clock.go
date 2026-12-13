package auth

import "time"

// nowFunc is swapped in tests that need to age a token without sleeping.
var nowFunc = time.Now
