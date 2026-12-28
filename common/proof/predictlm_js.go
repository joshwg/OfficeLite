//go:build js

package proof

import "time"

// The browser build has no engine: the n-gram predicts (predictlm.go).

func predictLM(string) (string, bool, bool) { return "", false, false }

// PredictionStatus: always the n-gram here.
func PredictionStatus() string { return "" }

// WaitPredict: nothing to wait for here.
func WaitPredict(time.Duration) bool { return true }

func resetPredictLM() {}
