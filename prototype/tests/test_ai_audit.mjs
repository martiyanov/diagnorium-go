import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

const locales = [
  ["", "ru", /^Да\./],
  ["en/", "en", /^Yes\./],
  ["es/", "es", /^Sí\./],
  ["zh-cn/", "zh-cn", /^是的/],
  ["hi/", "hi", /^हाँ/],
  ["ar/", "ar", /^نعم/],
  ["pt-br/", "pt-br", /^Sim\./],
  ["de/", "de", /^Ja\./],
  ["ja/", "ja", /^はい/],
];

for (const [base, slug, yesPattern] of locales) {
  const rel = base + "index.html";
  const s = read(rel);
  assert.ok(s.includes('id="ai-audit"'), `${rel}: AI audit section is missing`);
  assert.ok(s.includes('id="business"'), `${rel}: business card anchor is missing`);
  const heroOnly = (s.match(/<section class="hero">[\s\S]*?<\/section>/) || [""])[0];
  assert.ok(heroOnly && !heroOnly.includes("support@diagnorium.com"), `${rel}: AI audit contact moved back into the hero`);
  assert.ok(!heroOnly.includes("hero-audit"), `${rel}: old hero audit callout is still present`);
  assert.ok(s.includes('href="#ai-audit"'), `${rel}: link to AI audit is missing`);
  assert.ok(s.includes('href="#business"'), `${rel}: link to business terms is missing`);
  assert.ok(s.includes('mailto:support@diagnorium.com?subject=Diagnorium%20individual%20report%20review'), `${rel}: AI audit mailto is missing`);
  assert.ok(s.includes('mailto:support@diagnorium.com?subject=Diagnorium%20business'), `${rel}: business mailto is missing`);
  assert.ok(s.includes("support@diagnorium.com"), `${rel}: support email is not visible`);

  const section = (s.match(/<section id="ai-audit"[\s\S]*?<\/section>/) || [""])[0];
  assert.ok(section.includes("support@diagnorium.com"), `${rel}: email missing from the AI audit section`);
  assert.doesNotMatch(section, /\d[\d\s]*\s*(?:₽|руб\.?|€|\$)/, `${rel}: public prices must not appear in the AI audit section`);
  const form = (section.match(/<form[^>]*data-audit-form[\s\S]*?<\/form>/) || [""])[0];
  assert.ok(form, `${rel}: secure report upload form is missing`);
  assert.ok(form.includes('action="/api/report-request"'), `${rel}: form action is missing`);
  assert.ok(form.includes('method="post"') && form.includes('enctype="multipart/form-data"'), `${rel}: form method/enctype is missing`);
  assert.ok(form.includes('name="report"') && /accept="[^"]*\.json[^"]*\.html[^"]*"/.test(form), `${rel}: report file input must accept JSON and HTML`);
  assert.ok(form.includes('name="email"') && form.includes('name="message"'), `${rel}: contact fields are missing`);
  assert.match(form, /<input type="email" name="email"[^>]* required>/, `${rel}: email must be required for a review request`);
  assert.ok(form.includes('name="consent"') && form.includes('name="personal_consent"'), `${rel}: file and personal-data consents must be separate`);
  assert.ok(form.includes("required"), `${rel}: required checkbox is missing`);
  assert.match(form, /name="personal_consent" value="yes" required/, `${rel}: personal-data consent must be required`);
  assert.ok(form.includes('/privacy/') || form.includes('/en/privacy/'), `${rel}: privacy policy link is missing`);
  assert.ok(form.includes('name="website"') && form.includes('tabindex="-1"'), `${rel}: honeypot field is missing`);
  assert.ok(form.includes('name="lang"') && form.includes(`value="${slug}"`), `${rel}: locale field is missing or wrong`);
  assert.ok(form.includes("data-success=") && form.includes("{id}"), `${rel}: success template with request id is missing`);
  assert.ok(form.includes("data-success-confirm=") && form.includes("{id}"), `${rel}: email confirmation success template is missing`);
  assert.ok(form.includes("data-rate=") && form.includes("{seconds}"), `${rel}: throttling message template is missing`);
  assert.ok(form.includes('role="status"'), `${rel}: accessible upload status is missing`);
  assert.ok(s.includes('/assets/audit-form.js'), `${rel}: audit form script is not included`);

  const ld = JSON.parse((s.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/) || [])[1]);
  const faq = ld["@graph"].find((x) => x["@type"] === "FAQPage");
  assert.ok(faq, `${rel}: FAQPage is missing`);
  const reportAnswer = faq.mainEntity[3].acceptedAnswer.text;
  const linuxAnswer = faq.mainEntity[6].acceptedAnswer.text;
  assert.ok(reportAnswer.includes("support@diagnorium.com"), `${rel}: FAQ report answer has no email`);
  assert.match(linuxAnswer, yesPattern, `${rel}: Linux answer must start with yes`);
  assert.equal((s.split(reportAnswer).length - 1) >= 2, true, `${rel}: FAQ report answer must match visible + JSON-LD text`);
  assert.equal((s.split(linuxAnswer).length - 1) >= 2, true, `${rel}: Linux FAQ answer must match visible + JSON-LD text`);
  assert.doesNotMatch(s, /not selling Linux|not defending Windows|не продаёт Linux|не защищает Windows/i, `${rel}: old anti-Linux stance is still present`);
}

for (const rel of ["report/index.html", "en/report/index.html"]) {
  const s = read(rel);
  assert.ok(s.includes('class="report-audit"'), `${rel}: report-page CTA is missing`);
  assert.ok(s.includes("mailto:support@diagnorium.com?subject=Diagnorium%20individual%20report%20review"), `${rel}: report-page mailto is missing`);
  assert.ok(s.includes("support@diagnorium.com"), `${rel}: support email missing from the report page`);
  assert.ok(s.includes("../#business"), `${rel}: report page should link to business terms`);
  assert.ok(s.includes('id="report-review"'), `${rel}: embedded review form is missing`);
  assert.ok(s.includes('data-report-from-viewer'), `${rel}: review form is not attached to the loaded report`);
  assert.ok(s.includes('id="download-html"'), `${rel}: standalone HTML download button is missing`);
  assert.ok(s.includes('assets/audit-form.js'), `${rel}: shared form script is not loaded`);
}

for (const rel of ["report/report.js", "en/report/report.en.js"]) {
  const js = read(rel);
  assert.match(js, /result\.omarchyOffer \? omarchyFirstHtml\(data\)/, `${rel}: conditional Omarchy block is missing`);
  assert.match(js, /81UT|S145-15API/, `${rel}: Lenovo 81UT boot key hint is missing`);
  assert.match(js, /Fn\+F12/, `${rel}: Fn+F12 boot key is missing`);
  assert.match(js, /omarchy-usb\.ps1/, `${rel}: USB helper command is missing`);
  assert.match(js, /Free space install/, `${rel}: Free space install warning is missing`);
  assert.match(js, /Full disk install/, `${rel}: destructive Full disk warning is missing`);
}
assert.match(read("report/report.css"), /\.omarchy-first \{/);
assert.match(read("report/report.css"), /\.omarchy-warning \{/);
assert.match(read("report/report.css"), /\.omarchy-steps \{/);

const llms = read("llms.txt");
assert.ok(llms.includes("support@diagnorium.com"));
assert.match(llms, /Individual report review/i);
assert.doesNotMatch(llms, /Price and scope are agreed/i);
assert.match(read("report/report.css"), /\.report-audit \{/);
assert.match(read("style.css"), /\.audit-grid \{/);
assert.match(read("style.css"), /\.audit-form \{/);
assert.match(read("style.css"), /\.form-trap \{[^}]*clip:/);
assert.doesNotMatch(read("style.css"), /\.form-trap \{[^}]*left:\s*-/);
const auditJs = read("assets/audit-form.js");
assert.match(auditJs, /new FormData\(form\)/);
assert.match(auditJs, /data-report-from-viewer/);
assert.match(auditJs, /diagnorium-data/);
assert.match(auditJs, /bad_report_html/);
assert.match(auditJs, /is-success/);
assert.match(auditJs, /fetch\(form\.getAttribute\("action"\)/);
assert.match(auditJs, /Retry-After/);
assert.match(auditJs, /data-rate/);
assert.match(auditJs, /confirmation_sent/);

const omarchyPs1 = read("omarchy-usb.ps1");
assert.equal(omarchyPs1, read("en/omarchy-usb.ps1"), "RU/EN Omarchy helper copies must be identical");
assert.ok(omarchyPs1.includes("omarchy-4.6.1-x86.iso"));
assert.ok(omarchyPs1.includes("9421056d1963885737e2748ccd8e4c64776a04c335588c8dd70c97b621d4a594"));
assert.ok(omarchyPs1.includes("rufus-4.16p.exe"));
assert.ok(omarchyPs1.includes("Get-AuthenticodeSignature"));
assert.match(omarchyPs1, /Start-Process[^\r\n]*-ArgumentList[^\r\n]*-i/);
assert.doesNotMatch(omarchyPs1, /diskpart|Format-Volume|Clear-Disk|Remove-Partition/i, "helper must not select or erase a disk");

assert.ok(llms.includes("secure form at"));
assert.ok(llms.includes("up to 30 days"));

console.log("AI audit and business offer regression: OK (9 locales)");
