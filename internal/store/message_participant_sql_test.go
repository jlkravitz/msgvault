package store

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedFrequentParticipant gives participant 1 a long iMessage history in an
// archive that also has a small Slack source.
func seedFrequentParticipant(tb testing.TB, s *Store, messages int) {
	tb.Helper()
	for _, statement := range []string{
		`INSERT INTO sources(id, source_type, identifier) VALUES (1, 'apple_messages', 'local'), (2, 'slack', 'T01:UOWNER')`,
		`INSERT INTO conversations(id, source_id, source_conversation_id, conversation_type) VALUES (1, 1, 'chat', 'direct'), (2, 2, 'room', 'group')`,
		`INSERT INTO participants(id, display_name, email_address, phone_number) VALUES
			(1, 'Owner', 'owner@example.test', NULL),
			(2, 'Friend', NULL, '+15550000002'),
			(3, 'Room Member', 'member@example.test', NULL),
			(4, 'Slack Sender', 'sender@example.test', NULL),
			(5, 'Slack Recipient', 'recipient@example.test', NULL),
			(6, 'Slack Identifier', 'identifier@example.test', NULL),
			(7, 'Unused', 'unused@example.test', NULL)`,
		`INSERT INTO participant_identifiers(participant_id, identifier_type, identifier_value) VALUES (6, 'slack', 'U06')`,
		`INSERT INTO conversation_participants(conversation_id, participant_id) VALUES (1, 1), (1, 2), (2, 3)`,
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ` + strconv.Itoa(messages) + `)
			INSERT INTO messages(id, source_id, conversation_id, source_message_id, message_type, sender_id, is_from_me, sent_at)
			SELECT i, 1, 1, 'm' || i, 'imessage', 1 + i % 2, i % 2 = 0, datetime(1700000000 + i, 'unixepoch') FROM n`,
		`INSERT INTO message_recipients(message_id, participant_id, recipient_type, display_name)
			SELECT id, sender_id, 'from', '' FROM messages WHERE source_id = 1`,
		`INSERT INTO message_recipients(message_id, participant_id, recipient_type, display_name)
			SELECT id, 3 - sender_id, 'to', '' FROM messages WHERE source_id = 1`,
		`INSERT INTO messages(id, source_id, conversation_id, source_message_id, message_type, sender_id, sent_at)
			VALUES (1000001, 2, 2, 's1', 'slack', 4, '2024-01-01 00:00:00')`,
		`INSERT INTO message_recipients(message_id, participant_id, recipient_type, display_name) VALUES (1000001, 5, 'to', 'Slack Recipient')`,
	} {
		_, err := s.DB().ExecContext(tb.Context(), statement)
		require.NoError(tb, err)
	}
}

func TestSQLiteSharedChatProvenanceMatchesPerParticipantCheck(t *testing.T) {
	s := openTestStore(t)
	seedFrequentParticipant(t, s, 20)

	rows, err := s.DB().QueryContext(t.Context(), `SELECT p.id, `+participantChatProvenanceWhere("p.id")+`, `+
		sqliteSharedChatProvenanceWhere("p.id")+` FROM participants p ORDER BY p.id`)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, rows.Close()) })
	fromChat := map[int64]bool{}
	for rows.Next() {
		var id int64
		var perParticipant, shared bool
		require.NoError(t, rows.Scan(&id, &perParticipant, &shared))
		assert.Equal(t, perParticipant, shared, "participant %d", id)
		fromChat[id] = shared
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[int64]bool{1: false, 2: false, 3: true, 4: true, 5: true, 6: true, 7: false}, fromChat)
}

func TestMessageParticipantSQLUsesSharedChatProvenanceOnSQLite(t *testing.T) {
	s := openTestStore(t)
	for _, expression := range []string{participantSummarySenderSQL, participantDisplaySQL} {
		require.Contains(t, expression, participantChatProvenanceWhere("p.id"))
		assert.NotContains(t, s.messageParticipantSQL(expression), participantChatProvenanceWhere("p.id"))
	}
}
