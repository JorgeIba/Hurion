package data

import (
	"testing"
	"time"

	"github.com/JorgeIba/Hurion/app/customerr/dataerr"
	"github.com/stretchr/testify/require"
)

func proposalFixture(t *testing.T) (*DB, PendingConfirmation) {
	t.Helper()
	db := setupDB(t)
	t.Cleanup(db.CloseDB)
	classID, err := db.CreateClass(Class{ClassCode: "ac", Name: "AC class"})
	require.NoError(t, err)
	problemID, err := db.AddProblem(Problem{Name: "Two Sum", URL: "https://example.com/problem", ClassID: classID})
	require.NoError(t, err)
	require.NoError(t, db.EnsureUser(User{UserID: "student", DisplayName: "Student"}))
	pending := PendingConfirmation{MessageID: "original", UserID: "student", ProblemID: problemID}
	written, err := db.AddPendingConfirmation(pending)
	require.NoError(t, err)
	require.True(t, written)
	return db, pending
}

func TestACProposalRenewalAndApprovalRespectWriteOrder(t *testing.T) {
	for _, approveFirst := range []bool{false, true} {
		name := "renewal wins"
		if approveFirst {
			name = "approval wins"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db, original := proposalFixture(t)
			renewal := original
			renewal.MessageID = "renewed"
			if approveFirst {
				consumed, err := db.AcceptPendingConfirmation(original.MessageID)
				require.NoError(t, err)
				require.Equal(t, original, consumed)
				written, err := db.AddPendingConfirmation(renewal)
				require.NoError(t, err)
				require.False(t, written, "the final write must reject a proposal for an already recorded AC")
			} else {
				written, err := db.AddPendingConfirmation(renewal)
				require.NoError(t, err)
				require.True(t, written)
				_, err = db.AcceptPendingConfirmation(original.MessageID)
				require.True(t, dataerr.IsNotFound(err), "the replaced reference must not approve the renewal")
				_, err = db.RemovePendingConfirmation(original.MessageID)
				require.True(t, dataerr.IsNotFound(err), "the replaced reference must not reject the renewal")
				consumed, err := db.AcceptPendingConfirmation(renewal.MessageID)
				require.NoError(t, err)
				require.Equal(t, renewal, consumed)
			}
			solved, err := db.HasUserSolvedProblem(original.UserID, original.ProblemID)
			require.NoError(t, err)
			require.True(t, solved)
			_, err = db.RemovePendingConfirmation(renewal.MessageID)
			require.True(t, dataerr.IsNotFound(err))
		})
	}
}

func TestACProposalConsumptionDistinguishesSuccessAbsenceAndFailure(t *testing.T) {
	t.Parallel()
	db, pending := proposalFixture(t)
	consumed, err := db.RemovePendingConfirmation(pending.MessageID)
	require.NoError(t, err)
	require.Equal(t, pending, consumed)
	var solves int
	require.NoError(t, db.conn.QueryRow("SELECT COUNT(*) FROM solved_problems").Scan(&solves))
	require.Zero(t, solves)
	consumed, err = db.RemovePendingConfirmation(pending.MessageID)
	require.True(t, dataerr.IsNotFound(err))
	require.Empty(t, consumed)
	db.CloseDB()
	consumed, err = db.RemovePendingConfirmation(pending.MessageID)
	require.Error(t, err)
	require.False(t, dataerr.IsNotFound(err))
	require.Empty(t, consumed)
}

func TestACProposalAcceptanceRestoresPendingOnWriteFailure(t *testing.T) {
	t.Parallel()
	db, pending := proposalFixture(t)
	_, err := db.conn.Exec(`CREATE TRIGGER fail_approved_ac BEFORE INSERT ON solved_problems
 BEGIN SELECT RAISE(ABORT, 'simulated AC write failure'); END;`)
	require.NoError(t, err)
	consumed, err := db.AcceptPendingConfirmation(pending.MessageID)
	require.Error(t, err)
	require.False(t, dataerr.IsNotFound(err))
	require.Empty(t, consumed)
	userID, problemID, err := db.GetPendingConfirmation(pending.MessageID)
	require.NoError(t, err)
	require.Equal(t, pending.UserID, userID)
	require.Equal(t, pending.ProblemID, problemID)
	solved, err := db.HasUserSolvedProblem(userID, problemID)
	require.NoError(t, err)
	require.False(t, solved)
	_, err = db.conn.Exec("DROP TRIGGER fail_approved_ac")
	require.NoError(t, err)
	consumed, err = db.AcceptPendingConfirmation(pending.MessageID)
	require.NoError(t, err)
	require.Equal(t, pending, consumed)
}

func TestConcurrentACProposalDecisionsHaveOneWinner(t *testing.T) {
	t.Parallel()
	db, pending := proposalFixture(t)
	type outcome struct {
		approved bool
		pending  PendingConfirmation
		err      error
	}
	outcomes := make(chan outcome, 2)
	start := make(chan struct{})
	for _, approve := range []bool{true, false} {
		go func() {
			<-start
			var consumed PendingConfirmation
			var err error
			if approve {
				consumed, err = db.AcceptPendingConfirmation(pending.MessageID)
			} else {
				consumed, err = db.RemovePendingConfirmation(pending.MessageID)
			}
			outcomes <- outcome{approve, consumed, err}
		}()
	}
	close(start)
	winners := 0
	approved := false
	for range 2 {
		result := <-outcomes
		if result.err == nil {
			winners++
			approved = result.approved
			require.Equal(t, pending, result.pending)
		} else {
			require.True(t, dataerr.IsNotFound(result.err), "%v", result.err)
		}
	}
	require.Equal(t, 1, winners)
	solved, err := db.HasUserSolvedProblem(pending.UserID, pending.ProblemID)
	require.NoError(t, err)
	require.Equal(t, approved, solved)
}

func TestACApprovalUsesFirstProposalTime(t *testing.T) {
	db, pending := proposalFixture(t)
	var proposed time.Time
	require.NoError(t, db.conn.QueryRow("SELECT proposed_at FROM pending_confirmations").Scan(&proposed))
	require.WithinDuration(t, time.Now(), proposed, 10*time.Second)
	// Sunday 23:55 in Mexico City. Approval takes place in a later week.
	original := time.Date(2025, 1, 6, 5, 55, 0, 0, time.UTC)
	_, err := db.conn.Exec("UPDATE pending_confirmations SET proposed_at = ?", original)
	require.NoError(t, err)
	pending.MessageID = "replacement"
	written, err := db.AddPendingConfirmation(pending)
	require.NoError(t, err)
	require.True(t, written)
	var count int
	require.NoError(t, db.conn.QueryRow("SELECT COUNT(*) FROM solved_problems").Scan(&count))
	require.Zero(t, count)
	_, err = db.AcceptPendingConfirmation(pending.MessageID)
	require.NoError(t, err)
	var solved time.Time
	require.NoError(t, db.conn.QueryRow("SELECT solved_at FROM solved_problems").Scan(&solved))
	require.True(t, original.Equal(solved))
}

func TestLegacyProposalMigration(t *testing.T) {
	db, pending := proposalFixture(t)
	_, err := db.conn.Exec("ALTER TABLE pending_confirmations DROP COLUMN proposed_at")
	require.NoError(t, err)
	require.NoError(t, db.EnsureUser(User{UserID: "existing", DisplayName: "Existing"}))
	_, err = db.conn.Exec("INSERT INTO solved_problems VALUES ('existing', ?, '2020-01-01 00:00:00')", pending.ProblemID)
	require.NoError(t, err)
	require.NoError(t, applySchema(db.conn))
	require.NoError(t, applySchema(db.conn))
	var unknown bool
	require.NoError(t, db.conn.QueryRow("SELECT proposed_at IS NULL FROM pending_confirmations").Scan(&unknown))
	require.True(t, unknown)
	_, err = db.AcceptPendingConfirmation(pending.MessageID)
	require.NoError(t, err)
	var solved time.Time
	require.NoError(t, db.conn.QueryRow("SELECT solved_at FROM solved_problems WHERE user_id = ?", pending.UserID).Scan(&solved))
	require.WithinDuration(t, time.Now(), solved, 10*time.Second)
	require.NoError(t, db.conn.QueryRow("SELECT solved_at FROM solved_problems WHERE user_id = 'existing'").Scan(&solved))
	require.Equal(t, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), solved)
}

func TestMentorACUsesInsertionTimeDespitePendingProposal(t *testing.T) {
	for _, mode := range []string{"direct", "batch"} {
		t.Run(mode, func(t *testing.T) {
			db, pending := proposalFixture(t)
			_, err := db.conn.Exec("UPDATE pending_confirmations SET proposed_at = '2020-01-01 00:00:00'")
			require.NoError(t, err)
			if mode == "direct" {
				require.NoError(t, db.AddAC(pending.UserID, pending.ProblemID))
			} else {
				_, err = db.AddACBatch([]ACKey{{UserID: pending.UserID, ProblemID: pending.ProblemID}}, nil)
				require.NoError(t, err)
			}
			_, err = db.AcceptPendingConfirmation(pending.MessageID)
			require.NoError(t, err)
			var solved time.Time
			require.NoError(t, db.conn.QueryRow("SELECT solved_at FROM solved_problems").Scan(&solved))
			require.WithinDuration(t, time.Now(), solved, 10*time.Second)
		})
	}
}
