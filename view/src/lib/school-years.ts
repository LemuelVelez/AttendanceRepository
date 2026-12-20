import type { SchoolYearRecord, UploadRecord } from "@/lib/types"

const schoolYearDateFormatter = new Intl.DateTimeFormat("en-CA", {
  timeZone: "Asia/Manila",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
})

export function getManilaDate(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ""
  const parts = schoolYearDateFormatter.formatToParts(date)
  const year = parts.find((part) => part.type === "year")?.value
  const month = parts.find((part) => part.type === "month")?.value
  const day = parts.find((part) => part.type === "day")?.value
  return year && month && day ? `${year}-${month}-${day}` : ""
}

export function getSchoolYearLabel(period: SchoolYearRecord) {
  return `${period.name} / ${period.semester === "second_semester" ? "Second Semester" : "First Semester"}`
}

export function matchesSchoolYear(date: string, period: SchoolYearRecord) {
  return !!date && date >= period.starts_at && date <= period.ends_at
}

export function getUploadSchoolYears(upload: UploadRecord, periods: SchoolYearRecord[]) {
  if (upload.schoolYearId) return periods.filter((period) => period.id === upload.schoolYearId)
  const date = getManilaDate(upload.eventAt ?? upload.uploadedAt)
  return periods.filter((period) => matchesSchoolYear(date, period))
}
