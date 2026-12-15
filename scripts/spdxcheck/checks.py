#!/usr/bin/env python3
"""The SPDX output checks of scripts/spdxcheck.sh, run inside the pinned
validator image with --network none.

Reads /work/docs/<name>.spdx and /work/docs/<name>.spdx.json, one pair
per input, and the scanned trees in /work/inputs/<name>. For every pair
it runs the validators (tools-java Verify on both formats, pyspdxtools on
both, the SPDX 2.3 JSON schema on the JSON), then the checks a validator
does not make, printing one line per input and check and exiting 1 if
any line fails.
"""

import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile
import urllib.parse

WORK = sys.argv[1] if len(sys.argv) > 1 else "/work"
DOCS = os.path.join(WORK, "docs")
INPUTS = os.path.join(WORK, "inputs")
JAR = "/opt/tools-java/verify.jar"
SCHEMA = "/opt/spdx-schema.json"
EXCEPTIONS_FILE = "/opt/exception_ids.txt"

# Inputs where the scan obeys no ignore files, so every regular file on
# disk must be either in the document or counted in the package comment.
STRICT = {
    "unknown-id", "with-exception", "expressions", "empty", "unreadable",
    "binary", "weird-names", "maxsize", "inherit", "inherit-base",
    "library", "licenseref", "testdata",
}

lines = []
failures = 0


def record(name, check, ok, msg=""):
    global failures
    if not ok:
        failures += 1
    lines.append("%-16s %-30s %s%s" % (name, check, "PASS" if ok else "FAIL",
                                       ("  " + msg) if (msg and not ok) else ""))


def run(cmd):
    p = subprocess.run(cmd, capture_output=True, text=True)
    return p.returncode, (p.stdout + p.stderr).strip()


def tail(text, n=3):
    lines = [l.strip() for l in text.splitlines() if l.strip()]
    # Prefer the reason a validator gives, not trailing warnings.
    for i, l in enumerate(lines):
        if "not valid" in l or l.startswith("Error") or "ERROR" in l:
            return " | ".join(lines[i:i + n])[:400]
    return " | ".join(lines[-n:])[:400]


def load_exceptions():
    ids = set()
    with open(EXCEPTIONS_FILE) as f:
        for line in f:
            line = line.split("#", 1)[0].strip()
            if line:
                ids.add(line.lower())
    return ids


EXCEPTIONS = load_exceptions()


def resolve(srcdir, name):
    """The file a document fileName points at under the input tree. The
    name is "./"-prefixed and may be percent-encoded by the writer."""
    rel = name[2:] if name.startswith("./") else name
    for candidate in (rel, urllib.parse.unquote(rel)):
        p = os.path.join(srcdir, candidate)
        if os.path.isfile(p):
            return p
    return None


def digests(path):
    md5, sha1, sha256 = hashlib.md5(), hashlib.sha1(), hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            md5.update(chunk)
            sha1.update(chunk)
            sha256.update(chunk)
    return {"MD5": md5.hexdigest(), "SHA1": sha1.hexdigest(),
            "SHA256": sha256.hexdigest()}


def java_verify(path):
    code, out = run(["java", "-Dorg.spdx.useJARLicenseInfoOnly=true", "-jar", JAR, "Verify", path])
    return code == 0, tail(out)


def pyspdx(path):
    code, out = run(["pyspdxtools", "-i", path])
    return code == 0, tail(out)


def schema_check(path):
    try:
        import jsonschema
    except ImportError:
        return False, "jsonschema missing"
    with open(SCHEMA) as f:
        schema = json.load(f)
    with open(path, errors="replace") as f:
        doc = json.load(f)
    validator = jsonschema.validators.validator_for(schema)(schema)
    errors = sorted(validator.iter_errors(doc), key=str)
    if errors:
        return False, "; ".join(e.message[:160] for e in errors[:3])
    return True, ""


def doc_files(doc):
    return doc.get("files") or []


def package_of(doc):
    pkgs = doc.get("packages") or []
    return pkgs[0] if pkgs else {}


def comment_count(pkg):
    m = re.search(r"(\d+) file\(s\) could not be read", pkg.get("comment", ""))
    return int(m.group(1)) if m else 0


def info_value_ok(value):
    low = value.lower()
    if value in ("NOASSERTION", "NONE"):
        return True
    if low.startswith("licenseref-"):
        return True
    if low.startswith("documentref-"):
        return "licenseref-" in low
    if low in EXCEPTIONS:
        return False
    # A licence id: the SPDX validators check it against the list.
    return True


def check_extracted(name, jdoc):
    """Every LicenseRef- the document uses is declared with a name and a
    text, as SPDX 2.3 asks of a hasExtractedLicensingInfos entry, and no
    reference it does not use is declared (plan 5.2, item 5)."""
    used = set()
    for f in doc_files(jdoc):
        for v in f.get("licenseInfoInFiles", []):
            if v.lower().startswith("licenseref-"):
                used.add(v)
    for v in package_of(jdoc).get("licenseInfoFromFiles", []):
        if v.lower().startswith("licenseref-"):
            used.add(v)
    declared = {}
    for e in jdoc.get("hasExtractedLicensingInfos") or []:
        declared[e.get("licenseId", "")] = e
    undeclared = sorted(used - set(declared))
    spare = sorted(set(declared) - used)
    record(name, "extracted-used", not undeclared,
           "used and not declared: %s" % undeclared[:3])
    record(name, "extracted-no-spare", not spare,
           "declared and not used: %s" % spare[:3])
    empty = sorted(i for i, e in declared.items()
                   if not (e.get("name") or "").strip()
                   or not (e.get("extractedText") or "").strip())
    record(name, "extracted-full", not empty,
           "declared without a name or a text: %s" % empty[:3])


def check_document_checks(name, jdoc):
    srcdir = os.path.join(INPUTS, name)
    if not os.path.isdir(srcdir) and name == "inherit-base":
        # The default run scans the same folder as the --no-inherit
        # run: inherit holds the flagged one.
        srcdir = os.path.join(INPUTS, "inherit")
    have_src = os.path.isdir(srcdir)

    # Every file appears once, with a unique SPDXID, and points at a
    # file that is really there.
    seen_names, seen_ids = set(), set()
    dupes, missing = [], []
    for f in doc_files(jdoc):
        if f["fileName"] in seen_names:
            dupes.append(f["fileName"])
        seen_names.add(f["fileName"])
        if f["SPDXID"] in seen_ids:
            dupes.append(f["SPDXID"])
        seen_ids.add(f["SPDXID"])
        if have_src and resolve(srcdir, f["fileName"]) is None:
            missing.append(f["fileName"])
    record(name, "files-unique", not dupes, "duplicates: %s" % dupes[:3])
    record(name, "files-exist", not missing, "not on disk: %s" % missing[:3])

    # The checksums match the files on disk.
    bad_hashes = []
    if have_src:
        for f in doc_files(jdoc):
            path = resolve(srcdir, f["fileName"])
            if path is None:
                continue
            got = digests(path)
            for c in f.get("checksums", []):
                if got.get(c["algorithm"]) != c["checksumValue"]:
                    bad_hashes.append(f["fileName"] + ":" + c["algorithm"])
    record(name, "checksums", not bad_hashes, "wrong: %s" % bad_hashes[:3])

    # LicenseConcluded is NOASSERTION except where a file holds a valid
    # SPDX line: lc does not conclude from text.
    bad_concluded = []
    if have_src:
        for f in doc_files(jdoc):
            path = resolve(srcdir, f["fileName"])
            if path is None:
                continue
            with open(path, "rb") as fh:
                head = fh.read(1 << 20)
            if b"SPDX-License-Identifier" not in head and \
                    f.get("licenseConcluded") != "NOASSERTION":
                bad_concluded.append(f["fileName"])
    record(name, "concluded-rule", not bad_concluded,
           "concluded without an SPDX line: %s" % bad_concluded[:3])

    # LicenseInfoInFile holds licence ids or LicenseRefs, never an
    # exception id.
    bad_info = []
    pkg = package_of(jdoc)
    for f in doc_files(jdoc):
        for v in f.get("licenseInfoInFiles", []):
            if not info_value_ok(v):
                bad_info.append(f["fileName"] + ":" + v)
    for v in pkg.get("licenseInfoFromFiles", []):
        if not info_value_ok(v):
            bad_info.append("package:" + v)
    record(name, "info-not-exception", not bad_info, "bad: %s" % bad_info[:3])

    # Skipped files are accounted for, on the inputs with no ignore
    # rules: the package comment counts what the document leaves out.
    if name in STRICT and have_src:
        on_disk = set()
        for root, _, names in os.walk(srcdir):
            for n in names:
                p = os.path.join(root, n)
                if os.path.isfile(p):
                    on_disk.add(os.path.relpath(p, srcdir))
        in_doc = set()
        for f in doc_files(jdoc):
            rel = f["fileName"][2:] if f["fileName"].startswith("./") else f["fileName"]
            in_doc.add(urllib.parse.unquote(rel))
        missing_on_disk = on_disk - in_doc
        want = comment_count(pkg)
        record(name, "accounted-for", want == len(missing_on_disk),
               "comment says %d, %d file(s) absent from the document"
               % (want, len(missing_on_disk)))


def expr_text(value):
    """An expression with its brackets removed: the tools-java
    converter re-renders expressions with brackets lc does not write,
    and (A AND B) OR C means the same either way."""
    return re.sub(r"\s+", " ", value.replace("(", "").replace(")", "")).strip()


def normalise(doc):
    """The part of a document the tag-value and JSON forms must agree
    on, in a shape a conversion can be compared in."""
    pkg = package_of(doc)
    code = (pkg.get("packageVerificationCode") or {}).get(
        "packageVerificationCodeValue", "")
    files = {}
    for f in doc_files(doc):
        # No checksums: the tag-value form holds one FileChecksum per
        # file, so a conversion cannot carry all three. check_agreement
        # checks the ones it kept are among the document\'s.
        files[f["fileName"]] = [
            f.get("SPDXID", ""),
            expr_text(f.get("licenseConcluded", "")),
            sorted(f.get("licenseInfoInFiles", [])),
            f.get("licenseComments", ""),
        ]
    extracted = sorted((e.get("licenseId", ""), e.get("name", ""))
                       for e in (doc.get("hasExtractedLicensingInfos") or []))
    return {
        "spdxVersion": doc.get("spdxVersion"),
        "dataLicense": doc.get("dataLicense"),
        "SPDXID": doc.get("SPDXID"),
        "name": doc.get("name"),
        # SPDX 2.3 moved licenseListVersion into creationInfo; lc and
        # the tools-java converter both put it there in the JSON form.
        "licenseListVersion": (doc.get("creationInfo") or {}).get("licenseListVersion"),
        "creators": (doc.get("creationInfo") or {}).get("creators"),
        "package": [
            pkg.get("name"), pkg.get("SPDXID"), pkg.get("downloadLocation"),
            pkg.get("filesAnalyzed"), pkg.get("licenseConcluded"),
            pkg.get("licenseDeclared"), pkg.get("copyrightText"),
            sorted(pkg.get("licenseInfoFromFiles", [])), code,
            pkg.get("comment", ""),
        ],
        "files": files,
        "relationships": sorted(
            (r.get("spdxElementId"), r.get("relationshipType"),
             r.get("relatedSpdxElement"))
            for r in (doc.get("relationships") or [])),
        "extracted": extracted,
    }


def check_agreement(name, tv_path, json_path):
    """Tag-value and JSON describe the same document: convert the
    tag-value with tools-java and compare."""
    with tempfile.TemporaryDirectory() as tmp:
        out = os.path.join(tmp, "converted.json")
        code, msg = run(["java", "-Dorg.spdx.useJARLicenseInfoOnly=true", "-jar", JAR, "Convert", tv_path, out, "JSON"])
        if code != 0:
            record(name, "tag-json-agree", False, "Convert failed: " + tail(msg))
            return
        try:
            with open(out) as f:
                converted = json.load(f)
        except ValueError as e:
            record(name, "tag-json-agree", False, "Convert output: %s" % e)
            return
    with open(json_path) as f:
        original = json.load(f)
    a, b = normalise(converted), normalise(original)
    diffs = [k for k in a if a[k] != b.get(k)]
    # The checksums the conversion kept must be checksums of the file.
    kept = []
    for cf in converted.get("files") or []:
        want = {c["checksumValue"] for c in cf.get("checksums", [])}
        for of in doc_files(original):
            if of["fileName"] == cf["fileName"]:
                have = {c["checksumValue"] for c in of.get("checksums", [])}
                if not want <= have:
                    kept.append(cf["fileName"])
    record(name, "tag-json-agree", not diffs and not kept,
           "differ after conversion: %s%s" % (diffs[:5], ("; stray checksums: %s" % kept[:3]) if kept else ""))


def main():
    docs = sorted(f for f in os.listdir(DOCS) if f.endswith(".spdx"))
    for doc_name in docs:
        name = doc_name[: -len(".spdx")]
        tv_path = os.path.join(DOCS, doc_name)
        json_path = os.path.join(DOCS, name + ".spdx.json")
        if not os.path.isfile(json_path):
            record(name, "documents", False, "no %s.spdx.json" % name)
            continue
        record(name, "documents", True)

        ok, msg = java_verify(tv_path)
        record(name, "tools-java-verify(tv)", ok, msg)
        ok, msg = java_verify(json_path)
        record(name, "tools-java-verify(json)", ok, msg)
        ok, msg = pyspdx(tv_path)
        record(name, "pyspdxtools(tv)", ok, msg)
        ok, msg = pyspdx(json_path)
        record(name, "pyspdxtools(json)", ok, msg)
        ok, msg = schema_check(json_path)
        record(name, "json-schema", ok, msg)

        with open(json_path) as f:
            jdoc = json.load(f)
        check_document_checks(name, jdoc)
        check_extracted(name, jdoc)
        check_agreement(name, tv_path, json_path)

    # --no-inherit must not change the document: the same tree
    # scanned with and without it differs only in the time and the
    # namespace.
    inh = os.path.join(DOCS, "inherit.spdx.json")
    base = os.path.join(DOCS, "inherit-base.spdx.json")
    if os.path.isfile(inh) and os.path.isfile(base):
        with open(inh) as f:
            a = json.load(f)
        with open(base) as f:
            b = json.load(f)
        a.pop("documentNamespace", None)
        b.pop("documentNamespace", None)
        (a.get("creationInfo") or {}).pop("created", None)
        (b.get("creationInfo") or {}).pop("created", None)
        record("inherit", "inherit-stable", a == b,
               "--no-inherit changed the document")

    for line in lines:
        print(line)
    print("spdxcheck: %d checks, %d failure(s)" % (len(lines), failures))
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
