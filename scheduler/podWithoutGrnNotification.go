package scheduler

import (
	"Notification-Server/db"
	"Notification-Server/helpers"
	"Notification-Server/models"
	"encoding/json"

	"github.com/hibiken/asynq"
)

// InitPodWithoutGrnNotification registers a Friday 11:00 AM IST cron job for
// every entry in appointment_notification_settings that has
// send_pod_without_grn_notification = TRUE.
func InitPodWithoutGrnNotification() error {

	const cronExpr = "0 11 * * 5" // every Friday at 11:00 AM IST

	rows, err := db.GlobalDB.Query(`
		SELECT
			ans_id,
			admin_id,
			user_id,
			carrier_id,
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

	count := 0
	for rows.Next() {
		var setting models.CarrierAppointmentEmailSettings
		if err := rows.Scan(
			&setting.AnsID,
			&setting.AdminID,
			&setting.UserID,
			&setting.CarrierID,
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

		payload := models.PodWithoutGrnWorkerData{
			NotificationID: setting.AnsID,
			AdminID:        setting.AdminID,
			UserID:         setting.UserID,
			Settings:       setting,
		}

		payloadBytes, err := json.Marshal(payload)
		if err != nil {
			helpers.LogException("InitPodWithoutGrnNotification: failed to marshal payload", map[string]interface{}{
				"error":   err.Error(),
				"user_id": setting.UserID,
			})
			continue
		}

		task := asynq.NewTask(models.EmailPodWithoutGrnNotificationQueue, payloadBytes)

		id, err := Scheduler.Register(cronExpr, task)
		if err != nil {
			helpers.LogException("InitPodWithoutGrnNotification: failed to register task", map[string]interface{}{
				"error":   err.Error(),
				"user_id": setting.UserID,
			})
			continue
		}

		helpers.LogInfo("InitPodWithoutGrnNotification: scheduled task", map[string]interface{}{
			"task_id":   id,
			"cron_expr": cronExpr,
			"user_id":   setting.UserID,
		})
		count++
	}

	helpers.LogInfo("InitPodWithoutGrnNotification: finished scheduling tasks", map[string]interface{}{
		"scheduled_count": count,
	})
	return nil
}
