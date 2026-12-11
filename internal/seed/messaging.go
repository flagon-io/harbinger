package seed

import "github.com/flagon-io/harbinger/internal/typeid"

// Sender is a seeded workspace's sender: an address its email comes from, or a number its texts do.
type Sender struct {
	ID       typeid.SenderID
	Channel  string
	Name     string
	Address  string
	Purposes []string
}

// MessageTemplate is a seeded workspace's message template: what a kind of message says, by email, text or both.
type MessageTemplate struct {
	ID           typeid.MessageTemplateID
	Key          string
	Name         string
	Purpose      string
	Urgent       bool
	EmailSubject string
	EmailBody    string
	SMSBody      string
}

// DemoSenders are the demo's senders: an address and a number, the number registered for both purposes. The address
// is at example.com's reserved domain, and the number is a test number: the log transport records what they send.
var DemoSenders = []Sender{
	{typeid.SenderID(fixed(0x20, 1)), "email", "Demo Home Services", "hello@demo-home-services.example.com",
		[]string{"informational", "marketing"}},
	{typeid.SenderID(fixed(0x20, 2)), "sms", "Demo Home Services", "+15005550006",
		[]string{"informational", "marketing"}},
}

// DemoTemplates are the demo's templates: a reminder the day before a visit, the technician on the way, the report
// after it, and a seasonal offer.
var DemoTemplates = []MessageTemplate{
	{ID: typeid.MessageTemplateID(fixed(0x21, 1)), Key: "appointment_reminder", Name: "Appointment reminder",
		Purpose:      "informational",
		EmailSubject: "Your visit on {{ date }}",
		EmailBody: "Hi {{ first_name }},\n\nThis is a reminder of your visit on {{ date }}, between {{ window }}. " +
			"Reply to this email if you need to change it.\n\nDemo Home Services",
		SMSBody: "Demo Home Services: your visit is {{ date }}, between {{ window }}. Reply to this text to change it."},
	{ID: typeid.MessageTemplateID(fixed(0x21, 2)), Key: "on_my_way", Name: "On my way", Purpose: "informational",
		Urgent:  true,
		SMSBody: "Demo Home Services: {{ technician }} is on the way and should arrive around {{ eta }}."},
	{ID: typeid.MessageTemplateID(fixed(0x21, 3)), Key: "service_report", Name: "Service report",
		Purpose:      "informational",
		EmailSubject: "Your service report for {{ date }}",
		EmailBody: "Hi {{ first_name }},\n\n{{ technician }} finished your visit on {{ date }}.\n\nWhat we did:\n" +
			"{{ summary }}\n\nThanks for choosing us.\n\nDemo Home Services",
		SMSBody: "Demo Home Services: your visit on {{ date }} is done. Your report is in your email."},
	{ID: typeid.MessageTemplateID(fixed(0x21, 4)), Key: "seasonal_offer", Name: "Seasonal offer",
		Purpose:      "marketing",
		EmailSubject: "Book your {{ season }} tune-up",
		EmailBody: "Hi {{ first_name }},\n\n{{ season }} is coming. Book your tune-up before {{ deadline }} and " +
			"save {{ discount }}.",
		SMSBody: "Book your {{ season }} tune-up before {{ deadline }} and save {{ discount }}."},
}
