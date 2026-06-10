package scheduler

import (
	"Notification-Server/db"
	"Notification-Server/helpers"
	"Notification-Server/models"
	carrierWorker "Notification-Server/workers/carrier"
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/hibiken/asynq"
	"github.com/robfig/cron/v3"
)

// InitPodWithoutGrnNotification registers a Friday 11:00 AM IST cron job for
// every entry in appointment_notification_settings that has
// send_pod_without_grn_notification = TRUE.
// When Asynq (Redis) is unavailable it falls back to robfig/cron and calls
// the worker directly in-process.
func InitPodWithoutGrnNotification() error {

	const cronExpr = "0 11 * * 5" // every Friday at 11:00 AM IST

	rows, err := db.GlobalDB.Query(`
		SELECT
			ans_id,
			admin_id,
			user_id,
			carrier_id,
			channel,
			send_pod_without_grn_notification,
			pod_without_grn_to_emails,
			pod_without_grn_cc_emails
		FROM appointment_notification_settings
		WHERE send_pod_without_grn_notification = TRUE
	`)
	if err != nil {
		helpers.LogException("InitPodWithoutGrnNotification: failed to fetch settings", map[string]interface{}{
			"error": err.Error(),
		})
		return err
	}
	defer rows.Close()

	var payloads []models.PodWithoutGrnWorkerData

	for rows.Next() {
		var setting models.CarrierAppointmentEmailSettings
		if err := rows.Scan(
			&setting.AnsID,
			&setting.AdminID,
			&setting.UserID,
			&setting.CarrierID,
			&setting.Channel,
			&setting.SendPodWithoutGrnNotification,
			&setting.PodWithoutGrnToEmails,
			&setting.PodWithoutGrnCCEmails,
		); err != nil {
			helpers.LogException("InitPodWithoutGrnNotification: failed to scan row", map[string]interface{}{
				"error": err.Error(),
			})
			return err
		}

		if setting.PodWithoutGrnToEmails == nil {
			helpers.LogInfo("InitPodWithoutGrnNotification: skipping entry with no to-emails configured", map[string]interface{}{
				"ans_id":  setting.AnsID,
				"user_id": setting.UserID,
			})
			continue
		}

		payloads = append(payloads, models.PodWithoutGrnWorkerData{
			NotificationID: setting.AnsID,
			AdminID:        setting.AdminID,
			UserID:         setting.UserID,
			Settings:       setting,
		})
	}

	if len(payloads) == 0 {
		helpers.LogInfo("InitPodWithoutGrnNotification: no enabled settings found, nothing scheduled", nil)
		return nil
	}

	// --- Asynq path (Redis available) ---
	if Scheduler != nil {
		count := 0
		for _, payload := range payloads {
			payloadBytes, err := json.Marshal(payload)
			if err != nil {
				helpers.LogException("InitPodWithoutGrnNotification: failed to marshal payload", map[string]interface{}{
					"error":   err.Error(),
					"user_id": payload.UserID,
				})
				continue
			}
			task := asynq.NewTask(models.EmailPodWithoutGrnNotificationQueue, payloadBytes)
			id, err := Scheduler.Register(cronExpr, task)
			if err != nil {
				helpers.LogException("InitPodWithoutGrnNotification: failed to register task", map[string]interface{}{
					"error":   err.Error(),
					"user_id": payload.UserID,
				})
				continue
			}
			helpers.LogInfo("InitPodWithoutGrnNotification: scheduled via Asynq", map[string]interface{}{
				"task_id":   id,
				"cron_expr": cronExpr,
				"user_id":   payload.UserID,
			})
			count++
		}
		helpers.LogInfo("InitPodWithoutGrnNotification: finished scheduling tasks", map[string]interface{}{
			"scheduled_count": count,
		})
		return nil
	}

	// --- Stub path (no Redis) — use robfig/cron + direct worker call ---
	log.Println("[scheduler] pod-without-grn: Redis unavailable, running in stub mode via robfig/cron")

	istLocation, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return err
	}

	c := cron.New(cron.WithLocation(istLocation))

	for _, payload := range payloads {
		p := payload // capture for closure
		_, err := c.AddFunc(cronExpr, func() {
			payloadBytes, err := json.Marshal(p)
			if err != nil {
				helpers.LogException("InitPodWithoutGrnNotification stub: failed to marshal payload", map[string]interface{}{
					"error":   err.Error(),
					"user_id": p.UserID,
				})
				return
			}
			task := asynq.NewTask(models.EmailPodWithoutGrnNotificationQueue, payloadBytes)
			if err := carrierWorker.SendPodWithoutGrnEmail(context.Background(), task); err != nil {
				helpers.LogException("InitPodWithoutGrnNotification stub: worker error", map[string]interface{}{
					"error":   err.Error(),
					"user_id": p.UserID,
				})
			}
		})
		if err != nil {
			helpers.LogException("InitPodWithoutGrnNotification stub: failed to add cron func", map[string]interface{}{
				"error":   err.Error(),
				"user_id": p.UserID,
			})
			continue
		}
		helpers.LogInfo("InitPodWithoutGrnNotification: scheduled via robfig/cron (stub)", map[string]interface{}{
			"cron_expr": cronExpr,
			"user_id":   p.UserID,
		})
	}

	c.Start()
	return nil
}
