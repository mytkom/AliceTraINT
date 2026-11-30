package handler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDatasetBrowserDraftExpiry(t *testing.T) {
	drafts := datasetBrowserDrafts{items: make(map[string]*datasetBrowserDraft)}
	firstID, first := drafts.start(1)
	secondID, second := drafts.start(1)
	require.NotEqual(t, firstID, secondID)
	assert.Nil(t, drafts.get(firstID, 2))
	assert.Same(t, first, drafts.get(firstID, 1))

	first.lastUsed = time.Now().Add(-datasetBrowserIdleTime)
	assert.Nil(t, drafts.get(firstID, 1))
	assert.NotContains(t, drafts.items, firstID)

	second.lastUsed = time.Now().Add(-datasetBrowserIdleTime)
	drafts.nextSweep = time.Time{}
	thirdID, third := drafts.start(1)
	assert.NotContains(t, drafts.items, secondID)
	drafts.remove(thirdID, 2)
	assert.Same(t, third, drafts.get(thirdID, 1))
	drafts.remove(thirdID, 1)
	assert.Nil(t, drafts.get(thirdID, 1))
}
