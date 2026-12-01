package handlers

import (
	"errors"
	"log"
	"slices"

	"slack-review-notify/i18n"
	"slack-review-notify/models"
	"slack-review-notify/services"

	"gorm.io/gorm"
)

// handleUrgentReview runs the urgent review button and, when nobody was mentioned by
// this press, tells the user who pressed it why.
func handleUrgentReview(db *gorm.DB, task models.ReviewTask, userID string) {
	err := services.ActivateWaitingTaskUrgently(db, task, userID)
	if err == nil {
		log.Printf("urgent review requested: task=%s, user=%s", task.ID, userID)
		return
	}

	messageKey := "notify.urgent_review_failed"
	if errors.Is(err, services.ErrTaskNotWaiting) {
		// The task may have left waiting_business_hours after it was read, so the
		// current status decides the message.
		var current models.ReviewTask
		if rerr := db.Where("id = ?", task.ID).First(&current).Error; rerr == nil {
			task.Status = current.Status
		} else {
			log.Printf("urgent review task reload error (task: %s): %v", task.ID, rerr)
		}
		log.Printf("urgent review ignored: task=%s, user=%s, status=%s", task.ID, userID, task.Status)
		messageKey = urgentReviewIgnoredMessageKey(task.Status)
	} else {
		log.Printf("urgent review activation failed (task: %s, user: %s): %v", task.ID, userID, err)
	}

	if perr := services.PostEphemeral(task.SlackChannel, userID, i18n.L(task.Language)(messageKey)); perr != nil {
		log.Printf("urgent review ephemeral error (task: %s): %v", task.ID, perr)
	}
}

// urgentReviewIgnoredMessageKey picks the message for a press that found the task no
// longer waiting, from the task's current status.
func urgentReviewIgnoredMessageKey(status string) string {
	switch {
	case slices.Contains([]string{"done", "completed", "archived"}, status):
		return "notify.urgent_review_already_closed"
	case status == "waiting_business_hours":
		// Another activation held the task, failed to notify and put it back, so
		// nobody has been mentioned yet.
		return "notify.urgent_review_failed"
	default:
		return "notify.urgent_review_already_sent"
	}
}
