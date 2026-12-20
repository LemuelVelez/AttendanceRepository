import * as React from "react"
import {
  CalendarClock,
  ClipboardList,
  Download,
  Edit3,
  Eye,
  FileSpreadsheet,
  LoaderCircle,
  Trash2,
  XCircle,
} from "lucide-react"
import { toast } from "sonner"

import { WorkbookDialog } from "@/components/WorkbookDialog"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Separator } from "@/components/ui/separator"
import { api } from "@/lib/api"
import { getSchoolYearLabel } from "@/lib/school-years"
import type { RepositoryDeleteRequest, SchoolYearRecord, UploadDetail, UploadRecord, WorkbookSheet } from "@/lib/types"
import { formatBytes, formatDateTime, formatUploadGroup, parseRepositoryFilename, repositoryFilenamePreview } from "@/lib/utils"

type RepositoryListProps = {
  uploads: UploadRecord[]
  uploadSchoolYears: Map<string, SchoolYearRecord[]>
  admin: boolean
  loading: boolean
  hasActiveFilters: boolean
  onChanged: () => Promise<void> | void
}

type DetailMode = "read" | "download"
type MetadataConfirmation = "save" | "discard" | null

export function RepositoryList({ uploads, uploadSchoolYears, admin, loading, hasActiveFilters, onChanged }: RepositoryListProps) {
  const [detail, setDetail] = React.useState<UploadDetail | null>(null)
  const [detailMode, setDetailMode] = React.useState<DetailMode>("read")
  const [detailOpen, setDetailOpen] = React.useState(false)
  const [detailLoading, setDetailLoading] = React.useState(false)
  const [savingWorkbook, setSavingWorkbook] = React.useState(false)
  const [editTarget, setEditTarget] = React.useState<UploadRecord | null>(null)
  const [editTitle, setEditTitle] = React.useState("")
  const [editRepresentativeName, setEditRepresentativeName] = React.useState("")
  const [editCollege, setEditCollege] = React.useState("")
  const [savingMetadata, setSavingMetadata] = React.useState(false)
  const [reconfirmTarget, setReconfirmTarget] = React.useState<UploadRecord | null>(null)
  const [reconfirmingID, setReconfirmingID] = React.useState<string | null>(null)
  const [metadataConfirmation, setMetadataConfirmation] = React.useState<MetadataConfirmation>(null)
  const [downloadingID, setDownloadingID] = React.useState<string | null>(null)

  const [deleteRequestTarget, setDeleteRequestTarget] = React.useState<UploadRecord | null>(null)
  const [requesterName, setRequesterName] = React.useState("")
  const [requesterOffice, setRequesterOffice] = React.useState("")
  const [deleteReason, setDeleteReason] = React.useState("")
  const [submittingDeleteRequest, setSubmittingDeleteRequest] = React.useState(false)
  const [adminDeleteTarget, setAdminDeleteTarget] = React.useState<UploadRecord | null>(null)
  const [adminDeleteConfirmation, setAdminDeleteConfirmation] = React.useState("")
  const [deletingAdminUploadID, setDeletingAdminUploadID] = React.useState<string | null>(null)
  const [deleteRequests, setDeleteRequests] = React.useState<RepositoryDeleteRequest[]>([])
  const [deleteRequestsLoading, setDeleteRequestsLoading] = React.useState(false)
  const [reviewRequest, setReviewRequest] = React.useState<RepositoryDeleteRequest | null>(null)
  const [rejectingRequestID, setRejectingRequestID] = React.useState<number | null>(null)
  const [deleteApprovalTarget, setDeleteApprovalTarget] = React.useState<RepositoryDeleteRequest | null>(null)
  const [deletingRequestID, setDeletingRequestID] = React.useState<number | null>(null)

  React.useEffect(() => {
    if (typeof window !== "undefined") {
      window.localStorage.removeItem("attendance-repository-filename-overrides")
    }
  }, [])

  const loadDeleteRequests = React.useCallback(async () => {
    if (!admin) {
      setDeleteRequests([])
      return
    }

    setDeleteRequestsLoading(true)
    try {
      const response = await api.listDeleteRequests()
      setDeleteRequests(response.deleteRequests)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Unable to load deletion requests")
    } finally {
      setDeleteRequestsLoading(false)
    }
  }, [admin])

  React.useEffect(() => {
    void loadDeleteRequests()
  }, [loadDeleteRequests])

  const grouped = React.useMemo(() => {
    const groups = new Map<string, UploadRecord[]>()
    uploads.forEach((upload) => {
      const key = formatUploadGroup(upload.uploadedAt)
      groups.set(key, [...(groups.get(key) ?? []), upload])
    })
    return Array.from(groups.entries())
  }, [uploads])

  const pendingDeleteRequests = React.useMemo(
    () => deleteRequests.filter((request) => request.status === "pending"),
    [deleteRequests],
  )

  const openDetail = async (upload: UploadRecord, mode: DetailMode = "read") => {
    setDetail(null)
    setDetailMode(mode)
    setDetailLoading(true)
    setDetailOpen(true)
    try {
      const response = await api.getUpload(upload.id)
      setDetail(response)
    } catch (error) {
      setDetailOpen(false)
      toast.error(error instanceof Error ? error.message : "Load failed")
    } finally {
      setDetailLoading(false)
    }
  }

  const openMetadataEditor = (upload: UploadRecord) => {
    const parsedName = parseRepositoryFilename(upload.originalName)
    setEditTarget(upload)
    setEditTitle(parsedName.title)
    setEditRepresentativeName(upload.representativeName || parsedName.representativeName)
    setEditCollege(upload.college)
  }

  const editFilenamePreview = repositoryFilenamePreview(editTitle, editRepresentativeName)

  const saveMetadata = async () => {
    if (!editTarget) return

    const targetID = editTarget.id
    const nextTitle = editTitle.trim()
    const nextRepresentativeName = editRepresentativeName.trim()
    const nextCollege = editCollege.trim()

    setSavingMetadata(true)
    try {
      const response = await api.updateUpload(targetID, {
        title: nextTitle,
        representativeName: nextRepresentativeName,
        college: nextCollege,
      })

      if (detail?.upload.id === targetID) {
        setDetail(response)
      }

      toast.success("Repository metadata updated")
      setMetadataConfirmation(null)
      setEditTarget(null)
      await onChanged()
      if (admin) await loadDeleteRequests()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Update failed")
    } finally {
      setSavingMetadata(false)
    }
  }

  const reconfirmPenalyzeUpload = async () => {
    if (!reconfirmTarget) return
    const id = reconfirmTarget.id
    setReconfirmingID(id)
    try {
      await api.reconfirmPenalyzeUpload(id)
      toast.success("Previous Penalyze import reconfirmed. No attendance was reimported.")
      setReconfirmTarget(null)
      await onChanged()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Unable to reconfirm Penalyze upload")
    } finally {
      setReconfirmingID(null)
    }
  }

  const hasMetadataChanges = Boolean(
    editTarget &&
      (editFilenamePreview !== editTarget.originalName.trim() ||
        editCollege.trim() !== editTarget.college.trim()),
  )

  const closeMetadataEditor = () => {
    setMetadataConfirmation(null)
    setEditTarget(null)
    setEditTitle("")
    setEditRepresentativeName("")
    setEditCollege("")
  }

  const requestCloseMetadataEditor = () => {
    if (savingMetadata) return
    if (hasMetadataChanges) {
      setMetadataConfirmation("discard")
      return
    }
    closeMetadataEditor()
  }

  const confirmMetadataAction = async (event: React.MouseEvent<HTMLButtonElement>) => {
    event.preventDefault()
    if (metadataConfirmation === "save") {
      await saveMetadata()
      return
    }
    closeMetadataEditor()
  }

  const downloadUpload = async (upload: UploadRecord) => {
    setDownloadingID(upload.id)
    try {
      const blob = await api.downloadUpload(upload.id)
      const objectURL = URL.createObjectURL(blob)
      const anchor = document.createElement("a")
      anchor.href = objectURL
      anchor.download = upload.originalName
      document.body.appendChild(anchor)
      anchor.click()
      anchor.remove()
      window.setTimeout(() => URL.revokeObjectURL(objectURL), 0)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Download failed")
    } finally {
      setDownloadingID(null)
    }
  }

  const saveWorkbook = async (sheets: WorkbookSheet[]) => {
    if (!detail) return
    setSavingWorkbook(true)
    try {
      const response = await api.updateUpload(detail.upload.id, {
        college: detail.upload.college,
        sheets,
      })
      setDetail(response)
      toast.success("Workbook cells updated")
      await onChanged()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Workbook update failed")
      throw error
    } finally {
      setSavingWorkbook(false)
    }
  }

  const openDeleteRequest = (upload: UploadRecord) => {
    if (upload.deletionRequested) return
    setDeleteRequestTarget(upload)
    setRequesterName("")
    setRequesterOffice("")
    setDeleteReason("")
  }

  const submitDeleteRequest = async () => {
    if (!deleteRequestTarget) return

    const name = requesterName.trim()
    const office = requesterOffice.trim()
    const reason = deleteReason.trim()
    if (!name) {
      toast.error("Please provide your full name")
      return
    }
    if (!office) {
      toast.error("Please provide your SSG office/organization")
      return
    }
    if (!reason) {
      toast.error("Please provide a reason for deletion")
      return
    }

    setSubmittingDeleteRequest(true)
    try {
      await api.requestUploadDeletion(deleteRequestTarget.id, name, office, reason)
      toast.success("Deletion request submitted for admin review")
      setDeleteRequestTarget(null)
      setRequesterName("")
      setRequesterOffice("")
      setDeleteReason("")
      await onChanged()
      if (admin) await loadDeleteRequests()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Deletion request failed")
    } finally {
      setSubmittingDeleteRequest(false)
    }
  }

  const deleteUploadAsAdmin = async () => {
    if (!adminDeleteTarget) return

    const target = adminDeleteTarget
    if (adminDeleteConfirmation.trim().toUpperCase() !== "DELETE") {
      toast.error("Type DELETE to confirm permanent deletion")
      return
    }

    setDeletingAdminUploadID(target.id)
    try {
      await api.deleteUpload(target.id)
      toast.success("Repository data deleted")
      if (detail?.upload.id === target.id) {
        setDetail(null)
        setDetailOpen(false)
      }
      setAdminDeleteTarget(null)
      setAdminDeleteConfirmation("")
      await onChanged()
      await loadDeleteRequests()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Delete failed")
    } finally {
      setDeletingAdminUploadID(null)
    }
  }

  const rejectDeleteRequest = async () => {
    if (!reviewRequest) return

    setRejectingRequestID(reviewRequest.id)
    try {
      await api.rejectDeleteRequest(reviewRequest.id)
      toast.success("Deletion request rejected. The attendance file was kept.")
      setReviewRequest(null)
      await onChanged()
      await loadDeleteRequests()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Unable to reject deletion request")
    } finally {
      setRejectingRequestID(null)
    }
  }

  const preparePermanentDelete = () => {
    if (!reviewRequest) return
    setDeleteApprovalTarget(reviewRequest)
    setReviewRequest(null)
  }

  const approveDeleteRequest = async () => {
    if (!deleteApprovalTarget) return

    const target = deleteApprovalTarget
    setDeletingRequestID(target.id)
    try {
      await api.approveDeleteRequest(target.id)
      toast.success("Repository data deleted")
      if (detail?.upload.id === target.uploadId) {
        setDetail(null)
        setDetailOpen(false)
      }
      setDeleteApprovalTarget(null)
      await onChanged()
      await loadDeleteRequests()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "Delete failed")
    } finally {
      setDeletingRequestID(null)
    }
  }

  if (loading) {
    return (
      <div className="grid min-h-48 place-items-center rounded-xl border bg-card">
        <LoaderCircle className="h-7 w-7 animate-spin text-primary" />
      </div>
    )
  }

  return (
    <>
      <div className="space-y-8">
        {admin ? (
          <Card>
            <CardContent className="p-5">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex items-center gap-3">
                  <div className="rounded-lg bg-primary/10 p-2 text-primary">
                    <ClipboardList className="h-5 w-5" />
                  </div>
                  <div>
                    <h3 className="font-semibold">Deletion requests</h3>
                    <p className="text-sm text-muted-foreground">Review the reason before deciding whether to keep or permanently delete a file.</p>
                  </div>
                </div>
                <Badge variant="secondary">{pendingDeleteRequests.length} pending</Badge>
              </div>

              <div className="mt-5 space-y-3">
                {deleteRequestsLoading ? (
                  <div className="flex items-center gap-2 rounded-lg border p-4 text-sm text-muted-foreground">
                    <LoaderCircle className="h-4 w-4 animate-spin" /> Loading deletion requests...
                  </div>
                ) : pendingDeleteRequests.length === 0 ? (
                  <div className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
                    No pending deletion requests.
                  </div>
                ) : (
                  pendingDeleteRequests.map((request) => (
                    <div key={request.id} className="rounded-lg border p-4">
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 flex-wrap items-start gap-2">
                            <p className="min-w-0 flex-1 break-words font-medium [overflow-wrap:anywhere]" title={request.originalName}>
                              {request.originalName}
                            </p>
                            <Badge className="shrink-0" variant="outline">Pending review</Badge>
                          </div>
                          <p className="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">
                            {request.college} · Received {formatDateTime(request.uploadedAt)} · Requested {formatDateTime(request.requestedAt)}
                          </p>
                          <p className="mt-3 break-words text-sm [overflow-wrap:anywhere]"><span className="font-medium">Requester:</span> {request.requesterName}</p>
                          <p className="break-words text-sm [overflow-wrap:anywhere]"><span className="font-medium">SSG Office:</span> {request.requesterOffice}</p>
                          <p className="mt-2 whitespace-pre-wrap break-words text-sm [overflow-wrap:anywhere]">
                            <span className="font-medium">Reason:</span> {request.reason}
                          </p>
                        </div>
                        <Button className="min-h-10" variant="outline" size="sm" onClick={() => setReviewRequest(request)}>
                          Review
                        </Button>
                      </div>
                    </div>
                  ))
                )}
              </div>
            </CardContent>
          </Card>
        ) : null}

        {uploads.length === 0 ? (
          <div className="rounded-xl border border-dashed bg-card/70 p-12 text-center">
            <FileSpreadsheet className="mx-auto h-12 w-12 text-muted-foreground" />
            <h3 className="mt-4 font-semibold">{hasActiveFilters ? "No matching events" : "No saved attendance data"}</h3>
            <p className="mt-2 text-sm text-muted-foreground">
              {hasActiveFilters ? "Try another event name or adjust the school year / semester or college filter." : "Sync attendance from the SSG QR Scanner app to see records here."}
            </p>
          </div>
        ) : (
          grouped.map(([date, records]) => (
            <section key={date} className="space-y-3">
              <div className="flex items-center gap-3">
                <CalendarClock className="h-5 w-5 text-primary" />
                <h3 className="font-semibold">{date}</h3>
                <Badge variant="secondary">{records.length}</Badge>
                <Separator className="flex-1" />
              </div>

              <div className="grid gap-4 lg:grid-cols-2">
                {records.map((upload) => (
                  <Card key={upload.id} className="overflow-hidden">
                    <CardContent className="p-5">
                      <div className="flex items-start gap-4">
                        <div className="rounded-xl bg-primary/10 p-3 text-primary">
                          <FileSpreadsheet className="h-6 w-6" />
                        </div>
                        <div className="min-w-0 flex-1">
                          <div className="flex min-w-0 flex-wrap items-start gap-2">
                            <p className="min-w-0 flex-1 line-clamp-2 break-words font-semibold [overflow-wrap:anywhere] sm:line-clamp-none" title={upload.originalName}>
                              {upload.originalName}
                            </p>
                            {upload.source === "scanner" ? <Badge variant="outline">Scanner Sync</Badge> : <Badge variant="secondary">Archived import</Badge>}
                            {upload.deletionRequested ? <Badge className="shrink-0" variant="secondary">Deletion requested</Badge> : null}
                            {upload.penalyzeStatus === "uploaded" ? (
                              <Badge className="shrink-0 border-emerald-600 bg-emerald-600 text-white dark:border-emerald-500 dark:bg-emerald-700 dark:text-white" title={upload.penalyzeUploadedBy ? `Marked by ${upload.penalyzeUploadedBy}` : undefined}>Uploaded to Penalyze ✓</Badge>
                            ) : upload.penalyzeStatus === "outdated" ? (
                              <Badge className="shrink-0" variant="outline" title="Workbook changed after it was marked uploaded">Penalyze upload outdated</Badge>
                            ) : null}
                          </div>
                          <p className="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">{upload.college}{uploadSchoolYears.get(upload.id)?.length ? ` · ${uploadSchoolYears.get(upload.id)!.map(getSchoolYearLabel).join(" · ")}` : upload.schoolYear ? ` · S.Y. ${upload.schoolYear}` : ""}</p>
                          <p className="mt-1 break-words text-sm text-muted-foreground [overflow-wrap:anywhere]">
                            Representative: {upload.representativeName || "—"}
                          </p>
                          <div className="mt-3 flex flex-wrap gap-2">
                            <Badge variant="outline">{upload.source === "scanner" ? "First synced" : "Imported"}: {formatDateTime(upload.uploadedAt)}</Badge>
                          </div>
                          <p className="mt-3 text-xs text-muted-foreground">
                            {upload.rowCount} rows · {upload.sheetCount} sheets · generated file {formatBytes(upload.sizeBytes)}
                          </p>
                        </div>
                      </div>

                      <div className="mt-5 flex min-w-0 flex-wrap justify-end gap-2">
                        <Button className="min-h-10 max-w-full" variant="outline" size="sm" onClick={() => void openDetail(upload)}>
                          <Eye className="h-4 w-4" /> Read
                        </Button>
                        <Button className="min-h-10 max-w-full" variant="outline" size="sm" onClick={() => openMetadataEditor(upload)}>
                          <Edit3 className="h-4 w-4" /> Edit
                        </Button>
                        {admin && upload.penalyzeStatus === "outdated" ? (
                          <Button className="min-h-10 max-w-full" variant="outline" size="sm" onClick={() => setReconfirmTarget(upload)}>
                            Reconfirm Penalyze
                          </Button>
                        ) : null}
                        {admin ? (
                          <Button
                            variant="outline"
                            size="icon"
                            title="Preview before download"
                            aria-label={`Preview and download ${upload.originalName}`}
                            onClick={() => void openDetail(upload, "download")}
                          >
                            <Download className="h-4 w-4" />
                          </Button>
                        ) : null}
                        {admin ? (
                          <Button className="min-h-10 max-w-full" variant="destructive" size="sm" onClick={() => setAdminDeleteTarget(upload)}>
                            <Trash2 className="h-4 w-4" /> Delete
                          </Button>
                        ) : upload.deletionRequested ? (
                          <Button className="min-h-10 max-w-full" variant="outline" size="sm" disabled>
                            <ClipboardList className="h-4 w-4" /> Deletion requested
                          </Button>
                        ) : (
                          <Button className="min-h-10 max-w-full" variant="destructive" size="sm" onClick={() => openDeleteRequest(upload)}>
                            <Trash2 className="h-4 w-4" /> Request Delete
                          </Button>
                        )}
                      </div>
                    </CardContent>
                  </Card>
                ))}
              </div>
            </section>
          ))
        )}
      </div>

      {detailLoading && !detail ? (
        <Dialog open={detailOpen} onOpenChange={setDetailOpen}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Loading workbook data</DialogTitle>
              <DialogDescription>Reading saved rows from the database.</DialogDescription>
            </DialogHeader>
            <div className="grid h-40 place-items-center"><LoaderCircle className="h-7 w-7 animate-spin text-primary" /></div>
          </DialogContent>
        </Dialog>
      ) : null}

      {detail ? (
        <WorkbookDialog
          open={detailOpen}
          onOpenChange={(open) => { setDetailOpen(open); if (!open) setDetail(null) }}
          title={
            detailMode === "download"
              ? `Download preview: ${detail.upload.originalName}`
              : detail.upload.originalName
          }
          description={`${detail.upload.college} · ${detail.upload.source === "scanner" ? "First synced" : "Imported"} ${formatDateTime(detail.upload.uploadedAt)}`}
          sheets={detail.sheets}
          editable={admin && detailMode === "read"}
          saving={savingWorkbook}
          onSave={saveWorkbook}
          footer={detailMode === "download" && admin ? (
            <Button
              onClick={() => void downloadUpload(detail.upload)}
              disabled={downloadingID === detail.upload.id}
            >
              {downloadingID === detail.upload.id ? (
                <LoaderCircle className="h-4 w-4 animate-spin" />
              ) : (
                <Download className="h-4 w-4" />
              )}
              Download .xlsx
            </Button>
          ) : undefined}
        />
      ) : null}

      <Dialog
        open={Boolean(editTarget)}
        onOpenChange={(open) => {
          if (!open) requestCloseMetadataEditor()
        }}
      >
        <DialogContent className="max-h-[90dvh] w-[calc(100%-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Edit workbook details</DialogTitle>
            <DialogDescription>{admin ? "Change repository metadata. Use Read → Edit cells to modify saved workbook data." : "Change the repository filename and college metadata."}</DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-2">
            <div className="space-y-2">
              <Label htmlFor="edit-title">Title</Label>
              <Input
                id="edit-title"
                value={editTitle}
                onChange={(event) => setEditTitle(event.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-representative">College Representative</Label>
              <Input
                id="edit-representative"
                value={editRepresentativeName}
                onChange={(event) => setEditRepresentativeName(event.target.value)}
                placeholder="John Doe"
              />
            </div>
            <div className="min-w-0 rounded-md bg-muted/50 p-3">
              <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Final filename</p>
              <p className="mt-1 break-words text-sm font-medium [overflow-wrap:anywhere]" title={editFilenamePreview || undefined}>
                {editFilenamePreview || "Complete both required fields to preview the filename."}
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="edit-college">College</Label>
              <Input id="edit-college" value={editCollege} onChange={(event) => setEditCollege(event.target.value)} />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={requestCloseMetadataEditor} disabled={savingMetadata}>Cancel</Button>
            <Button
              onClick={() => setMetadataConfirmation("save")}
              disabled={savingMetadata || !editTitle.trim() || !editRepresentativeName.trim() || !editFilenamePreview || !editCollege.trim() || !hasMetadataChanges}
            >
              {savingMetadata ? <LoaderCircle className="h-4 w-4 animate-spin" /> : null}
              Save details
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog
        open={Boolean(metadataConfirmation)}
        onOpenChange={(open) => {
          if (!open && !savingMetadata) setMetadataConfirmation(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {metadataConfirmation === "save" ? "Save repository details?" : "Discard repository changes?"}
            </AlertDialogTitle>
            <AlertDialogDescription className="break-words [overflow-wrap:anywhere]">
              {metadataConfirmation === "save"
                ? `This will update ${editTarget ? editTarget.originalName : "the file"} to ${editFilenamePreview || "the new filename"} under ${editCollege.trim()}.`
                : "Your unsaved repository detail changes will be lost."}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={savingMetadata}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className={
                metadataConfirmation === "save"
                  ? undefined
                  : "bg-destructive text-destructive-foreground hover:bg-destructive/90"
              }
              onClick={confirmMetadataAction}
              disabled={savingMetadata}
            >
              {savingMetadata ? <LoaderCircle className="h-4 w-4 animate-spin" /> : null}
              {metadataConfirmation === "save" ? "Save details" : "Discard changes"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={Boolean(reconfirmTarget)}
        onOpenChange={(open) => {
          if (!open && reconfirmingID === null) setReconfirmTarget(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Reconfirm the existing Penalyze upload?</AlertDialogTitle>
            <AlertDialogDescription className="break-words [overflow-wrap:anywhere]">
              Review {reconfirmTarget?.originalName ?? "this workbook"} first. Reconfirm only if its attendance sheets,
              rows, and college still match what was already saved in Penalyze. This only clears the old outdated status;
              it does not import or change any attendance records. If the data changed, review and import it in Penalyze instead.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={reconfirmingID !== null}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={(event) => {
                event.preventDefault()
                void reconfirmPenalyzeUpload()
              }}
              disabled={reconfirmingID !== null}
            >
              {reconfirmingID !== null ? <LoaderCircle className="h-4 w-4 animate-spin" /> : null}
              I verified it is unchanged
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={Boolean(adminDeleteTarget)}
        onOpenChange={(open) => {
          if (!open && deletingAdminUploadID === null) {
            setAdminDeleteTarget(null)
            setAdminDeleteConfirmation("")
          }
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Permanently delete attendance data?</AlertDialogTitle>
            <AlertDialogDescription className="break-words [overflow-wrap:anywhere]">
              This will permanently delete {adminDeleteTarget ? adminDeleteTarget.originalName : "this attendance file"}, including its workbook sheets and attendance rows. This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {adminDeleteTarget?.deletionRequested ? (
            <div className="rounded-lg border bg-muted/30 p-4 text-sm text-muted-foreground">
              This file also has a pending deletion request. Deleting it now will complete that pending request automatically.
            </div>
          ) : null}
          <div className="space-y-2">
            <Label htmlFor="admin-delete-confirmation">
              Type DELETE to confirm
            </Label>
            <Input
              id="admin-delete-confirmation"
              value={adminDeleteConfirmation}
              onChange={(event) => setAdminDeleteConfirmation(event.target.value)}
              placeholder="DELETE"
              disabled={deletingAdminUploadID !== null}
              autoComplete="off"
            />
          </div>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deletingAdminUploadID !== null}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={(event) => {
                event.preventDefault()
                void deleteUploadAsAdmin()
              }}
              disabled={deletingAdminUploadID !== null}
            >
              {deletingAdminUploadID !== null ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
              Delete Permanently
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <Dialog
        open={Boolean(deleteRequestTarget)}
        onOpenChange={(open) => {
          if (!open && !submittingDeleteRequest) {
            setDeleteRequestTarget(null)
            setRequesterName("")
            setRequesterOffice("")
            setDeleteReason("")
          }
        }}
      >
        <DialogContent className="max-h-[90dvh] w-[calc(100%-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Request deletion</DialogTitle>
            <DialogDescription className="break-words [overflow-wrap:anywhere]">
              Request deletion of {deleteRequestTarget ? deleteRequestTarget.originalName : "this attendance file"}. An admin must review the reason before anything is deleted.
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 py-2">
            <div className="space-y-2">
              <Label htmlFor="requester-name">Full name</Label>
              <Input
                id="requester-name"
                placeholder="John Doe"
                value={requesterName}
                onChange={(event) => setRequesterName(event.target.value)}
                disabled={submittingDeleteRequest}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="requester-office">SSG Office/Organization</Label>
              <Input
                id="requester-office"
                placeholder="CCS Representative"
                value={requesterOffice}
                onChange={(event) => setRequesterOffice(event.target.value)}
                disabled={submittingDeleteRequest}
              />
            </div>
            <div className="space-y-2">
            <Label htmlFor="delete-reason">Reason for deletion</Label>
            <textarea
              id="delete-reason"
              className="flex min-h-28 w-full min-w-0 rounded-md border border-input bg-background px-3 py-2 text-sm shadow-sm placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring disabled:cursor-not-allowed disabled:opacity-50"
              placeholder="Explain why this attendance file should be deleted."
              value={deleteReason}
              onChange={(event) => setDeleteReason(event.target.value)}
              disabled={submittingDeleteRequest}
            />
            </div>
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setDeleteRequestTarget(null)
                setDeleteReason("")
              }}
              disabled={submittingDeleteRequest}
            >
              Cancel
            </Button>
            <Button onClick={() => void submitDeleteRequest()} disabled={submittingDeleteRequest || !requesterName.trim() || !requesterOffice.trim() || !deleteReason.trim()}>
              {submittingDeleteRequest ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <ClipboardList className="h-4 w-4" />}
              Submit Request
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={Boolean(reviewRequest)}
        onOpenChange={(open) => {
          if (!open && rejectingRequestID === null) setReviewRequest(null)
        }}
      >
        <DialogContent className="max-h-[90dvh] w-[calc(100%-2rem)] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Review deletion request</DialogTitle>
            <DialogDescription className="break-words [overflow-wrap:anywhere]">
              {reviewRequest ? `${reviewRequest.originalName} · ${reviewRequest.college} · Requested ${formatDateTime(reviewRequest.requestedAt)}` : "Review the submitted deletion request."}
            </DialogDescription>
          </DialogHeader>
          {reviewRequest ? (
            <div className="space-y-3 py-2">
              <div className="rounded-lg border bg-muted/30 p-4 space-y-2">
                <p className="break-words text-sm [overflow-wrap:anywhere]"><span className="font-medium">Requester:</span> {reviewRequest.requesterName}</p>
                <p className="break-words text-sm [overflow-wrap:anywhere]"><span className="font-medium">SSG Office:</span> {reviewRequest.requesterOffice}</p>
                <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Reason for deletion</p>
                <p className="mt-2 whitespace-pre-wrap break-words text-sm [overflow-wrap:anywhere]">{reviewRequest.reason}</p>
              </div>
              <p className="text-sm text-muted-foreground">
                Rejecting keeps the workbook unchanged. Permanent deletion requires one more confirmation.
              </p>
            </div>
          ) : null}
          <DialogFooter>
            <Button variant="outline" onClick={() => setReviewRequest(null)} disabled={rejectingRequestID !== null}>
              Cancel
            </Button>
            <Button variant="outline" onClick={() => void rejectDeleteRequest()} disabled={rejectingRequestID !== null}>
              {rejectingRequestID !== null ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <XCircle className="h-4 w-4" />}
              Keep File
            </Button>
            <Button variant="destructive" onClick={preparePermanentDelete} disabled={rejectingRequestID !== null}>
              <Trash2 className="h-4 w-4" /> Delete Permanently
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <AlertDialog
        open={Boolean(deleteApprovalTarget)}
        onOpenChange={(open) => {
          if (!open && deletingRequestID === null) setDeleteApprovalTarget(null)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Permanently delete attendance data?</AlertDialogTitle>
            <AlertDialogDescription className="break-words [overflow-wrap:anywhere]">
              You reviewed the deletion request for {deleteApprovalTarget?.originalName ?? "this file"}. This permanently removes the workbook, sheets, and attendance rows. This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {deleteApprovalTarget ? (
            <div className="rounded-lg border bg-muted/30 p-4">
              <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Submitted reason</p>
              <p className="mt-2 whitespace-pre-wrap break-words text-sm [overflow-wrap:anywhere]">{deleteApprovalTarget.reason}</p>
            </div>
          ) : null}
          <AlertDialogFooter>
            <AlertDialogCancel disabled={deletingRequestID !== null}>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              onClick={(event) => {
                event.preventDefault()
                void approveDeleteRequest()
              }}
              disabled={deletingRequestID !== null}
            >
              {deletingRequestID !== null ? <LoaderCircle className="h-4 w-4 animate-spin" /> : <Trash2 className="h-4 w-4" />}
              Delete Permanently
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
