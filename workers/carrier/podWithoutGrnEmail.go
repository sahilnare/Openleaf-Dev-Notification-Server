package carrierWorker

import (
	"Notification-Server/db"
	"Notification-Server/helpers"
	"Notification-Server/models"
	"Notification-Server/templates"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

func SendPodWithoutGrnEmail(ctx context.Context, task *asynq.Task) error {
	defer func() {
		if r := recover(); r != nil {
			helpers.LogException("[worker] pod-without-grn email worker panic recovered", map[string]interface{}{
				"panic":     r,
				"task_type": task.Type(),
				"task_data": string(task.Payload()),
			})
		}
	}()

	helpers.LogInfo("[worker] pod-without-grn email worker started", map[string]interface{}{
		"task_type": task.Type(),
		"task_data": string(task.Payload()),
	})

	if task == nil {
		return nil
	}

	var data models.PodWithoutGrnWorkerData
	if err := json.Unmarshal(task.Payload(), &data); err != nil {
		helpers.LogException("[worker] pod-without-grn failed to unmarshal payload", map[string]interface{}{
			"error":   err.Error(),
			"payload": string(task.Payload()),
		})
		return err
	}

	query := `
		SELECT
			o.order_id,
			o.lr_number,
			o.po_number,
			o.channel,
			o.carrier_name,
			o.invoice_number,
			o.total_invoice_value,
			o.total_cartons,
			o.customer_city,
			o.customer_pincode,
			oa.delivered_at
		FROM orders o
		LEFT JOIN order_activity oa ON o.order_id = oa.order_id
		WHERE
			o.user_id = $1
			AND oa.is_pod_received = TRUE
			AND (oa.is_grn_received = FALSE OR oa.is_grn_received IS NULL)
			AND ($2::text IS NULL OR LOWER(o.channel) = LOWER($2))
	`

	var channelFilter *string
	if data.Settings.Channel != nil && *data.Settings.Channel != "" {
		channelFilter = data.Settings.Channel
	}

	orders := []models.PodWithoutGrnOrderData{}
	if err := db.GlobalDB.Select(&orders, query, data.UserID, channelFilter); err != nil {
		helpers.LogException("[worker] pod-without-grn failed to fetch orders", map[string]interface{}{
			"error":   err.Error(),
			"user_id": data.UserID,
		})
		return err
	}

	helpers.LogInfo("[worker] pod-without-grn fetched orders", map[string]interface{}{
		"user_id":      data.UserID,
		"channel":      data.Settings.Channel,
		"orders_count": len(orders),
	})

	if len(orders) == 0 {
		helpers.LogInfo("[worker] pod-without-grn no pending orders, skipping email", map[string]interface{}{
			"user_id": data.UserID,
			"channel": data.Settings.Channel,
		})
		return nil
	}

	var tableRows strings.Builder
	for i, o := range orders {
		poStr := "N/A"
		if o.PONumber != nil && len(*o.PONumber) > 0 {
			poStr = strings.Join(*o.PONumber, ", ")
		}
		deliveredAt := "N/A"
		if o.DeliveredAt != nil {
			deliveredAt = helpers.FormatDateDDMMYYYYHHMM(o.DeliveredAt)
		}
		tableRows.WriteString(fmt.Sprintf(`
			<tr>
				<td>%d</td>
				<td>%s</td>
				<td>%s</td>
				<td>%s</td>
				<td>%s</td>
				<td>%s</td>
				<td>%.2f</td>
				<td>%d</td>
				<td>%s</td>
				<td>%s</td>
				<td>%s</td>
			</tr>`,
			i+1,
			helpers.DerefStringPointer(o.LRNumber),
			poStr,
			strings.ToUpper(o.Channel),
			o.CarrierName,
			helpers.DerefStringPointer(o.InvoiceNumber),
			helpers.DerefFloatPointer(o.Amount),
			helpers.DerefIntPointer(o.TotalCartons),
			helpers.DerefStringPointer(o.CustomerCity),
			helpers.DerefStringPointer(o.CustomerPin),
			deliveredAt,
		))
	}

	body := fmt.Sprintf(templates.PodWithoutGrnEmailTemplate, tableRows.String())

	now := helpers.GetISTTime()
	weekStr := now.Format("02 Jan 2006")

	channelLabel := ""
	if data.Settings.Channel != nil && *data.Settings.Channel != "" {
		channelLabel = fmt.Sprintf("[%s] ", strings.ToUpper(*data.Settings.Channel))
	}
	subject := fmt.Sprintf("%sPending GRN Report – POD Received, GRN Awaited (%s)", channelLabel, weekStr)

	displayCompanyName := helpers.GetDisplayCompanyName(data.UserID)
	if displayCompanyName != nil && *displayCompanyName != "" {
		subject = fmt.Sprintf("%s <> %s", subject, *displayCompanyName)
	}

	if data.Settings.PodWithoutGrnToEmails == nil {
		helpers.LogInfo("[worker] pod-without-grn no to-emails configured, skipping", map[string]interface{}{
			"user_id": data.UserID,
		})
		return nil
	}
	toEmails := strings.Split(*data.Settings.PodWithoutGrnToEmails, ",")
	ccEmails := []string{}
	if data.Settings.PodWithoutGrnCCEmails != nil {
		ccEmails = strings.Split(*data.Settings.PodWithoutGrnCCEmails, ",")
	}

	helpers.LogInfo("[worker] pod-without-grn sending email", map[string]interface{}{
		"to":          toEmails,
		"cc":          ccEmails,
		"subject":     subject,
		"orders_count": len(orders),
	})

	if err := helpers.SendEmail(helpers.B2B_EMAIL, toEmails, ccEmails, subject, body, true, []string{}); err != nil {
		helpers.LogException("[worker] pod-without-grn failed to send email", map[string]interface{}{
			"error":   err.Error(),
			"user_id": data.UserID,
		})

		_, logErr := helpers.InsertNotificationLog(&models.Notification{
			NotificationID: uuid.New(),
			Sender:         helpers.B2B_EMAIL,
			Receiver:       *data.Settings.PodWithoutGrnToEmails,
			ReceiverCC:     data.Settings.PodWithoutGrnCCEmails,
			Method:         "email",
			Type:           models.EmailPodWithoutGrnNotificationQueue,
			Status:         "worker_error",
			SentAt:         nil,
		})
		if logErr != nil {
			helpers.LogException("[worker] pod-without-grn failed to log error notification", map[string]interface{}{
				"error": logErr.Error(),
			})
		}
		return err
	}

	sentAt := helpers.GetISTTime().Add(5 * time.Second)
	for _, o := range orders {
		notificationID := uuid.New()
		_, logErr := helpers.InsertNotificationLog(&models.Notification{
			NotificationID: notificationID,
			OrderID:        o.OrderID,
			Sender:         helpers.B2B_EMAIL,
			Receiver:       *data.Settings.PodWithoutGrnToEmails,
			ReceiverCC:     data.Settings.PodWithoutGrnCCEmails,
			Method:         "email",
			Type:           models.EmailPodWithoutGrnNotificationQueue,
			Status:         "sent",
			SentAt:         &sentAt,
		})
		if logErr != nil {
			helpers.LogException("[worker] pod-without-grn failed to log sent notification", map[string]interface{}{
				"error":    logErr.Error(),
				"order_id": o.OrderID,
			})
		}
	}

	helpers.LogInfo("[worker] pod-without-grn email sent successfully", map[string]interface{}{
		"user_id":      data.UserID,
		"orders_count": len(orders),
	})

	return nil
}
