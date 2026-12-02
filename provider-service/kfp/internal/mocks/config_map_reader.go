//go:build unit

package mocks

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockConfigMapReader struct {
	mock.Mock
}

func (m *MockConfigMapReader) Data(
	ctx context.Context,
	name string,
) (map[string]string, error) {
	args := m.Called(ctx, name)
	var data map[string]string
	if arg0 := args.Get(0); arg0 != nil {
		data = arg0.(map[string]string)
	}
	return data, args.Error(1)
}
