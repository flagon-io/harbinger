import assert from "node:assert/strict";
import { test } from "node:test";

import {
  MAX_FILE_BYTES,
  type FileVersion,
  type RecordFile,
  attachmentsPath,
  filePath,
  fileState,
  formatBytes,
  isImage,
  shownVersion,
  unusableFile,
  uploadName,
  uploadType,
} from "./files.ts";

const ws = "workspace_01kc54x3swfmn9p7jcbnq7z2mw";
const job = "job_01kc54x3swfmn9p7jcbnq7z2mv";
const file = "file_01kc54x3swfmn9p7jcbnq7z2mx";

test("a record's files are under its object and ID, a file's under the workspace", () => {
  assert.equal(
    attachmentsPath(ws, "fieldservice.job", job),
    `/workspaces/${ws}/objects/fieldservice.job/records/${job}/attachments`,
  );
  assert.equal(
    attachmentsPath(ws, "fieldservice.job", job, file),
    `/workspaces/${ws}/objects/fieldservice.job/records/${job}/attachments/${file}`,
  );
  assert.equal(filePath(ws, file), `/workspaces/${ws}/files/${file}`);
  assert.equal(filePath(ws, file, "link"), `/workspaces/${ws}/files/${file}/link`);
});

test("a file's type is declared bare and lowercase, or as unknown", () => {
  assert.equal(uploadType("image/JPEG"), "image/jpeg");
  assert.equal(uploadType("text/plain; charset=utf-8"), "text/plain");
  assert.equal(uploadType(""), "application/octet-stream");
  assert.equal(uploadType("not a type"), "application/octet-stream");
  assert.equal(
    uploadType("application/vnd.openxmlformats-officedocument.wordprocessingml.document"),
    "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
  );
});

test("an empty file, or one past 64 MB, can't be uploaded", () => {
  assert.equal(unusableFile({ name: "a.jpg", size: 1 }), undefined);
  assert.equal(unusableFile({ name: "a.jpg", size: MAX_FILE_BYTES }), undefined);
  assert.match(unusableFile({ name: "a.jpg", size: 0 }) ?? "", /a\.jpg is empty/);
  assert.match(unusableFile({ name: "a.mov", size: MAX_FILE_BYTES + 1 }) ?? "", /too large/);
});

test("a name is trimmed, cut to 255 characters, never empty", () => {
  assert.equal(uploadName("  before.jpg "), "before.jpg");
  assert.equal(uploadName("   "), "Untitled");
  const long = "é".repeat(300);
  assert.equal(Array.from(uploadName(long)).length, 255);
  assert.equal(uploadName(`${"a".repeat(254)}😀😀`), `${"a".repeat(254)}😀`);
});

test("sizes read as people say them", () => {
  assert.equal(formatBytes(512), "512 B");
  assert.equal(formatBytes(2048), "2.0 KB");
  assert.equal(formatBytes(2.4 * 1024 * 1024), "2.4 MB");
  assert.equal(formatBytes(40 * 1024 * 1024), "40 MB");
});

const version = (v: Partial<FileVersion>): FileVersion => ({
  id: "filever_01kc54x3swfmn9p7jcbnq7z2my",
  number: 1,
  content_type: "image/jpeg",
  size: 10,
  state: "ready",
  scan: "skipped",
  rejected_reason: null,
  captured_at: null,
  created_at: "2026-12-10T14:02:11Z",
  ...v,
});

const recordFile = (f: Partial<RecordFile>): RecordFile => ({
  id: file,
  name: "before.jpg",
  attachments: [],
  version: 1,
  created_by: null,
  created_at: "2026-12-10T14:02:11Z",
  updated_at: "2026-12-10T14:02:11Z",
  ...f,
});

test("a file is ready once a version is, and says why not otherwise", () => {
  assert.deepEqual(fileState(recordFile({ current_version: version({}) })), {
    label: "Ready",
    ready: true,
    failed: false,
  });
  assert.equal(fileState(recordFile({ pending_version: version({ state: "checking" }) })).label, "Checking");
  assert.equal(fileState(recordFile({ pending_version: version({ state: "uploading" }) })).label, "Not uploaded");
  const refused = fileState(
    recordFile({ pending_version: version({ state: "rejected", rejected_reason: "It isn't a picture." }) }),
  );
  assert.deepEqual(refused, { label: "Refused: It isn't a picture.", ready: false, failed: true });
});

test("a row shows the version people read, else the one on its way", () => {
  const ready = version({ size: 1 });
  const pending = version({ size: 2, state: "uploading" });
  assert.equal(shownVersion(recordFile({ current_version: ready, pending_version: pending })), ready);
  assert.equal(shownVersion(recordFile({ pending_version: pending })), pending);
  assert.equal(shownVersion(recordFile({})), undefined);
  assert.ok(isImage("image/webp"));
  assert.ok(!isImage("application/pdf"));
});
