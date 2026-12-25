package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"mathtrainer/internal/model"
)

// scheduleIntervals are the review steps in days, indexed by level.
var scheduleIntervals = []int{1, 3, 7, 14}

const scheduleDateLayout = "2006-01-02"

const reviewQueueLimit = 20

func isScheduleKind(kind string) bool {
	return kind == "literacy-known" || kind == "literacy-hesitant" || kind == "literacy-unknown"
}

func (h *ChineseHandler) scheduleDate(days int) string {
	return learningTime(h.now()).AddDate(0, 0, days).Format(scheduleDateLayout)
}

// updateSchedule applies one literacy mark to the review schedule.
func (h *ChineseHandler) updateSchedule(ctx context.Context, tx *sql.Tx, character, kind string) error {
	var level int
	err := tx.QueryRowContext(ctx, `SELECT level FROM chinese_review_schedule WHERE character=?`, character).Scan(&level)
	scheduled := err == nil
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("load schedule: %w", err)
	}
	switch {
	case kind == "literacy-unknown":
		return h.saveSchedule(ctx, tx, character, 0, h.scheduleDate(1))
	case kind == "literacy-hesitant" && !scheduled:
		return h.saveSchedule(ctx, tx, character, 0, h.scheduleDate(1))
	case kind == "literacy-hesitant":
		return h.saveSchedule(ctx, tx, character, level, h.scheduleDate(scheduleIntervals[level]))
	case !scheduled:
		return nil
	case level+1 >= len(scheduleIntervals):
		if _, err := tx.ExecContext(ctx, `DELETE FROM chinese_review_schedule WHERE character=?`, character); err != nil {
			return fmt.Errorf("graduate schedule: %w", err)
		}
		return nil
	default:
		return h.saveSchedule(ctx, tx, character, level+1, h.scheduleDate(scheduleIntervals[level+1]))
	}
}

func (h *ChineseHandler) saveSchedule(ctx context.Context, tx *sql.Tx, character string, level int, due string) error {
	if level < 0 || level >= len(scheduleIntervals) {
		level = len(scheduleIntervals) - 1
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO chinese_review_schedule(character,level,next_due,updated_at)
		VALUES(?,?,?,datetime('now'))
		ON CONFLICT(character) DO UPDATE SET
			level=excluded.level, next_due=excluded.next_due, updated_at=datetime('now')`,
		character, level, due)
	if err != nil {
		return fmt.Errorf("save schedule: %w", err)
	}
	return nil
}

func (h *ChineseHandler) reviewQueue(c *gin.Context) {
	rows, err := h.db.QueryContext(c, `
		SELECT character FROM chinese_review_schedule
		WHERE next_due <= ? ORDER BY next_due, character LIMIT ?`,
		h.scheduleDate(0), reviewQueueLimit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, model.APIError{Error: err.Error()})
		return
	}
	var chars []string
	for rows.Next() {
		var ch string
		if err := rows.Scan(&ch); err != nil {
			rows.Close()
			c.JSON(http.StatusInternalServerError, model.APIError{Error: err.Error()})
			return
		}
		chars = append(chars, ch)
	}
	rows.Close()
	items := make([]model.ChineseItem, 0, len(chars))
	for _, ch := range chars {
		items = append(items, h.loadScheduledItem(c, ch))
	}
	h.attachChineseStats(c, items)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// loadScheduledItem finds the character's details in the review catalog or
// the weekly items; a bare item is returned when neither knows it.
func (h *ChineseHandler) loadScheduledItem(ctx context.Context, ch string) model.ChineseItem {
	item := model.ChineseItem{Character: ch}
	var words string
	err := h.db.QueryRowContext(ctx, `
		SELECT pinyin,tone,meaning,words_json,example_sentence,pinyin_hint,shape_hint
		FROM chinese_review_catalog WHERE character=?`, ch).
		Scan(&item.Pinyin, &item.Tone, &item.Meaning, &words, &item.ExampleSentence, &item.PinyinHint, &item.ShapeHint)
	if err != nil {
		err = h.db.QueryRowContext(ctx, `
			SELECT id,pinyin,tone,meaning,words_json,example_sentence,pinyin_hint,shape_hint
			FROM chinese_items WHERE character=? ORDER BY id DESC LIMIT 1`, ch).
			Scan(&item.ID, &item.Pinyin, &item.Tone, &item.Meaning, &words, &item.ExampleSentence, &item.PinyinHint, &item.ShapeHint)
	}
	if err == nil {
		_ = json.Unmarshal([]byte(words), &item.Words)
	}
	return item
}
