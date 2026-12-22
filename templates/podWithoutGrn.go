package templates

// PodWithoutGrnEmailTemplate renders a weekly digest of orders that have POD
// received but GRN still pending. The single %s placeholder is replaced with
// the generated HTML table rows.
//
// TODO: replace the greeting / body text below with the exact copy provided by the team.
var PodWithoutGrnEmailTemplate = `
<html>
	<head>
		<style>
			body  { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; color: #333; line-height: 1.5; margin: 0; padding: 20px; }
			.summary-table { width: 100%%; border-collapse: collapse; font-size: 13px; margin-top: 16px; }
			.summary-table th, .summary-table td { border: 1px solid #ddd; padding: 8px 10px; text-align: left; }
			.summary-table th { background: #f5f5f5; font-weight: bold; }
			.summary-table tr:nth-child(even) { background: #fafafa; }
			.footer { margin-top: 30px; font-size: 13px; color: #555; }
		</style>
	</head>
	<body>
		<p>Dear Team,</p>
		<p>Please find below the weekly summary of shipments for which Proof of Delivery (POD) has been received but Goods Receipt Note (GRN) is still pending.</p>
		<p>Kindly review the list and coordinate with the respective channel teams to ensure GRN is processed at the earliest to avoid delays in reconciliation and invoice clearance.</p>

		<table class="summary-table">
			<thead>
				<tr>
					<th>#</th>
					<th>LR Number</th>
					<th>PO Number</th>
					<th>Channel</th>
					<th>Carrier</th>
					<th>Invoice No.</th>
					<th>Invoice Value</th>
					<th>Cartons</th>
					<th>Customer City</th>
					<th>Pincode</th>
					<th>Delivered At</th>
				</tr>
			</thead>
			<tbody>
				%s
			</tbody>
		</table>

		<div class="footer">
			<p>This is an automated weekly notification. Please do not reply to this email.</p>
			<p>Regards,<br/>Openleaf B2B Team</p>
		</div>
	</body>
</html>
`
