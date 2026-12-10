# Prints an OpenAPI YAML extract: the listed paths, and the listed components, by indentation.
BEGIN {
  split("/me|/me/calendar|/me/calendarView/delta()|/me/events|/me/events/{event-id}|/me/contacts|/subscriptions|/subscriptions/{subscription-id}", p, "|")
  for (i in p) { paths["  " p[i] ":"] = 1; paths["  '" p[i] "':"] = 1 }
  split("microsoft.graph.event|microsoft.graph.outlookItem|microsoft.graph.entity|microsoft.graph.dateTimeTimeZone|microsoft.graph.location|microsoft.graph.contact|microsoft.graph.emailAddress|microsoft.graph.typedEmailAddress|microsoft.graph.user|microsoft.graph.directoryObject|microsoft.graph.calendar|microsoft.graph.itemBody|microsoft.graph.singleValueLegacyExtendedProperty|microsoft.graph.eventCollectionResponse|microsoft.graph.contactCollectionResponse|BaseDeltaFunctionResponse|BaseCollectionPaginationCountResponse|top|skip|search|filter|count|error|microsoft.graph.ODataErrors.ODataError|microsoft.graph.subscription", c, "|")
  for (i in c) comps["    " c[i] ":"] = 1
  section = ""
  print "openapi: 3.0.4"
}
/^paths:$/ { section = "paths"; print; next }
/^components:$/ { section = "components"; print; next }
/^[a-z]/ { section = "other"; on = 0; next }
section == "paths" {
  if ($0 ~ /^  [^ ]/) on = ($0 in paths)
  if (on) print
  next
}
section == "components" {
  if ($0 ~ /^  [^ ]/) { sub_ = $0; on = 0; if (sub_ ~ /^  (schemas|responses|parameters):$/) print; next }
  if (sub_ !~ /^  (schemas|responses|parameters):$/) next
  if ($0 ~ /^    [^ ]/) on = ($0 in comps)
  if (on) print
}
