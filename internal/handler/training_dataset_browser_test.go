package handler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDatasetBrowserDraftExpiry(t *testing.T) {
	drafts := newDatasetBrowserDrafts(100 * time.Millisecond)
	id, _ := drafts.start(1)
	assert.Nil(t, drafts.get(id, 2, false))
	initial, _ := drafts.list(1, 1)
	require.Len(t, initial, 1)
	require.NotNil(t, drafts.get(id, 1, false))
	resumed, _ := drafts.list(1, 1)
	assert.Equal(t, initial, resumed)
	other, _ := drafts.list(2, 1)
	assert.Empty(t, other)

	assert.Eventually(t, func() bool {
		drafts.mu.Lock()
		defer drafts.mu.Unlock()
		return len(drafts.items) == 0
	}, time.Second, 5*time.Millisecond)
	assert.Nil(t, drafts.get(id, 1, false))
}

func TestDatasetBrowserDraftList(t *testing.T) {
	drafts := newDatasetBrowserDrafts(time.Hour)
	ids := make([]string, 0, datasetDraftPageSize+1)
	for i := 0; i <= datasetDraftPageSize; i++ {
		id, _ := drafts.start(1)
		ids = append(ids, id)
		t.Cleanup(func() { drafts.remove(id, 1) })
	}
	first, hasNext := drafts.list(1, 1)
	require.Len(t, first, datasetDraftPageSize)
	assert.True(t, hasNext)
	assert.Equal(t, ids[len(ids)-1], first[0].ID)
	second, hasNext := drafts.list(1, 2)
	require.Len(t, second, 1)
	assert.False(t, hasNext)
	assert.Equal(t, ids[0], second[0].ID)

	drafts.remove(ids[0], 2)
	require.NotNil(t, drafts.get(ids[0], 1, true))
	first, _ = drafts.list(1, 1)
	assert.Equal(t, ids[0], first[0].ID)
	drafts.remove(ids[0], 1)
	assert.Nil(t, drafts.get(ids[0], 1, false))
}
