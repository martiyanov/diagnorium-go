/*
 * Submit the optional individual report-review request without leaving the page.
 * Uses same-origin fetch to /api/report-request. No third-party requests.
 * A form on the report page may set form._diagnoriumReportFile, so the already
 * loaded JSON is sent without a second file-picker step.
 */
(function () {
  "use strict";

  var SUCCESS = {
    ru: { title: "Заявка принята", dupe: "Заявка уже принята", id: "Номер заявки", email: "Ответ придёт на", next: "Что дальше", steps: ["Я посмотрю ваш диагностический отчёт.", "Свяжусь с вами по email, если понадобятся уточнения.", "После разбора пришлю результат на этот адрес."], noResend: "Повторно отправлять файл не нужно.", copySent: "Копия отчёта уже отправлена на этот email.", copyFailed: "Письмо-подтверждение не удалось отправить, но заявка принята.", dupeNote: "Этот же отчёт уже был отправлен с этим email. Повторно ничего отправлять не нужно." },
    en: { title: "Request received", dupe: "Request already received", id: "Request ID", email: "Reply goes to", next: "What happens next", steps: ["I will look at your diagnostic report.", "I will email you if I need to clarify anything.", "After the review, I will send the result to this address."], noResend: "You do not need to send the file again.", copySent: "A copy of the report has already been sent to this email.", copyFailed: "The confirmation email could not be sent, but your request was received.", dupeNote: "This report has already been submitted from this email. Nothing needs to be sent again." },
    es: { title: "Solicitud recibida", dupe: "Solicitud ya recibida", id: "Número de solicitud", email: "La respuesta llegará a", next: "Qué pasa después", steps: ["Revisaré tu informe de diagnóstico.", "Te escribiré por email si necesito aclarar algún detalle.", "Después de la revisión, enviaré el resultado a esta dirección."], noResend: "No hace falta volver a enviar el archivo.", copySent: "Ya hemos enviado una copia del informe a este email.", copyFailed: "No pudimos enviar el correo de confirmación, pero la solicitud sí se recibió.", dupeNote: "Este informe ya se envió desde este email. No hace falta enviarlo otra vez." },
    de: { title: "Anfrage erhalten", dupe: "Anfrage bereits erhalten", id: "Anfragenummer", email: "Antwort geht an", next: "Wie es weitergeht", steps: ["Ich sehe mir Ihren Diagnosebericht an.", "Ich melde mich per E-Mail, falls ich etwas klären muss.", "Nach der Prüfung sende ich das Ergebnis an diese Adresse."], noResend: "Sie müssen die Datei nicht erneut senden.", copySent: "Eine Kopie des Berichts wurde bereits an diese E-Mail-Adresse gesendet.", copyFailed: "Die Bestätigungsmail konnte nicht versendet werden, die Anfrage wurde aber erhalten.", dupeNote: "Dieser Bericht wurde von dieser E-Mail-Adresse bereits gesendet. Sie müssen nichts erneut senden." },
    "pt-br": { title: "Pedido recebido", dupe: "Pedido já recebido", id: "Número do pedido", email: "A resposta irá para", next: "O que acontece agora", steps: ["Vou analisar o seu relatório de diagnóstico.", "Escreverei por e-mail se precisar esclarecer algo.", "Depois da revisão, enviarei o resultado para este endereço."], noResend: "Não é preciso enviar o arquivo novamente.", copySent: "Uma cópia do relatório já foi enviada para este e-mail.", copyFailed: "Não foi possível enviar o e-mail de confirmação, mas o pedido foi recebido.", dupeNote: "Este relatório já foi enviado com este e-mail. Não é preciso enviar novamente." },
    "zh-cn": { title: "申请已收到", dupe: "申请已收到", id: "申请编号", email: "回复将发送至", next: "接下来", steps: ["我将查看您的诊断报告。", "如需确认细节，我会通过邮件联系您。", "复核完成后，我会把结果发送到这个邮箱。"], noResend: "无需再次发送文件。", copySent: "报告副本已发送至此邮箱。", copyFailed: "确认邮件发送失败，但申请已收到。", dupeNote: "该报告已通过此邮箱提交，无需再次发送。" },
    hi: { title: "अनुरोध प्राप्त हुआ", dupe: "अनुरोध पहले ही प्राप्त है", id: "अनुरोध संख्या", email: "जवाब यहाँ आएगा", next: "आगे क्या होगा", steps: ["मैं आपकी डायग्नोस्टिक रिपोर्ट देखूँगा।", "अगर कुछ स्पष्ट करना होगा तो मैं email पर लिखूँगा।", "समीक्षा के बाद परिणाम इस email पर भेजूँगा।"], noResend: "फ़ाइल दोबारा भेजने की ज़रूरत नहीं है।", copySent: "रिपोर्ट की प्रति इस email पर भेज दी गई है।", copyFailed: "पुष्टि email नहीं भेजा जा सका, पर अनुरोध मिल गया है।", dupeNote: "यही रिपोर्ट इस email से पहले भेजी जा चुकी है। दोबारा भेजने की ज़रूरत नहीं है।" },
    ar: { title: "تم استلام الطلب", dupe: "الطلب مُستلم بالفعل", id: "رقم الطلب", email: "يصل الرد إلى", next: "ماذا بعد", steps: ["سأراجع تقرير التشخيص الخاص بك.", "سأكتب إليك بالبريد إذا احتجت إلى توضيح شيء.", "بعد المراجعة سأرسل النتيجة إلى هذا البريد."], noResend: "لا داعي لإرسال الملف مرة أخرى.", copySent: "أُرسلت نسخة من التقرير إلى هذا البريد.", copyFailed: "تعذر إرسال بريد التأكيد، لكن الطلب وصل إلينا.", dupeNote: "أُرسل هذا التقرير من هذا البريد من قبل. لا داعي لإرساله مرة أخرى." },
    ja: { title: "申請を受け付けました", dupe: "申請はすでに受け付け済みです", id: "申請番号", email: "返信先", next: "これから", steps: ["診断レポートを確認します。", "確認したいことがあればメールでご連絡します。", "レビュー後、結果をこのメールアドレスにお送りします。"], noResend: "ファイルを再送する必要はありません。", copySent: "レポートのコピーはこのメールアドレスに送信済みです。", copyFailed: "確認メールを送信できませんでしたが、申請は受け付けました。", dupeNote: "同じレポートはこのメールアドレスからすでに送信済みです。再送は不要です。" }
  };

  function esc(value) {
    return String(value == null ? "" : value).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }

  function langFor(form) {
    var field = form.querySelector('[name="lang"]');
    var lang = field && field.value ? field.value : "en";
    return SUCCESS[lang] || SUCCESS.en;
  }

  function successHtml(form, data, email) {
    var t = langFor(form);
    var title = data.duplicate === true ? t.dupe : t.title;
    var parts = [
      '<span class="audit-success-title">' + esc(title) + "</span>",
      '<span class="audit-success-id">' + esc(t.id) + ": <strong>" + esc(data.id || "—") + "</strong></span>",
      '<span class="audit-success-email">' + esc(t.email) + ": <strong>" + esc(email) + "</strong></span>"
    ];
    if (data.duplicate === true) {
      parts.push('<span class="audit-success-note">' + esc(t.dupeNote) + "</span>");
    } else {
      parts.push('<span class="audit-success-next">' + esc(t.next) + "</span>");
      parts.push('<span class="audit-success-step">1. ' + esc(t.steps[0]) + "</span>");
      parts.push('<span class="audit-success-step">2. ' + esc(t.steps[1]) + "</span>");
      parts.push('<span class="audit-success-step">3. ' + esc(t.steps[2]) + "</span>");
      parts.push('<span class="audit-success-note">' + esc(t.noResend) + "</span>");
    }
    parts.push('<span class="audit-success-mail">' + esc(data.confirmation_sent === true ? t.copySent : t.copyFailed) + "</span>");
    return parts.join("");
  }

  function extractEmbeddedReport(text) {
    var match = text.match(/<script[^>]*id=["']diagnorium-data["'][^>]*>([\s\S]*?)<\/script>/i);
    if (!match) return null;
    try {
      var data = JSON.parse(match[1]);
      return data && typeof data === "object" && !Array.isArray(data) ? data : null;
    } catch (err) {
      return null;
    }
  }

  async function normalizeReportFile(file) {
    if (!file) return file;
    var isHTML = /\.html?$/i.test(file.name || "") || file.type === "text/html";
    if (!isHTML) return file;
    var text = await file.text();
    var data = extractEmbeddedReport(text);
    if (!data) throw new Error(/0\.3\.0-go-preview/.test(text) ? "old_report_html" : "bad_report_html");
    return new File([JSON.stringify(data)], (file.name || "diagnorium-report.html").replace(/\.html?$/i, "") + ".json", { type: "application/json" });
  }

  var forms = document.querySelectorAll("[data-audit-form]");
  for (var i = 0; i < forms.length; i++) {
    (function (form) {
      var status = form.querySelector(".audit-form-status");
      var submit = form.querySelector('button[type="submit"]');
      var original = submit ? submit.textContent : "";
      var busy = false;
      if (!status || !submit) return;

      function cooldown(seconds) {
        var until = Date.now() + seconds * 1000;
        return new Promise(function (resolve) {
          submit.disabled = true;
          var tick = function () {
            var left = Math.max(0, Math.ceil((until - Date.now()) / 1000));
            status.textContent = (form.getAttribute("data-rate") || "Try again later.").replace("{seconds}", String(left));
            status.classList.add("is-error");
            if (left <= 0) resolve();
            else setTimeout(tick, 250);
          };
          tick();
        });
      }

      form.addEventListener("submit", async function (event) {
        event.preventDefault();
        if (busy || !form.reportValidity()) return;
        busy = true;
        submit.disabled = true;
        submit.textContent = form.getAttribute("data-sending") || original;
        status.textContent = "";
        status.classList.remove("is-ok", "is-error", "is-success");

        var emailField = form.querySelector('[name="email"]');
        var email = emailField ? emailField.value.trim() : "";

        var sent = false;
        try {
          var input = form.querySelector('input[type="file"][name="report"]');
          var file = form.hasAttribute("data-report-from-viewer")
            ? form._diagnoriumReportFile
            : (input && input.files && input.files[0]);
          if (!file) throw new Error("no_report_file");
          file = await normalizeReportFile(file);
          var payload = new FormData(form);
          payload.set("report", file, file.name || "diagnorium-report.json");
          var response = await fetch(form.getAttribute("action"), {
            method: "POST",
            body: payload,
            headers: { "Accept": "application/json" },
            credentials: "same-origin"
          });
          var retryAfter = response.status === 429 ? (parseInt(response.headers.get("Retry-After") || "60", 10) || 60) : 0;
          var data = null;
          try { data = await response.json(); } catch (err) {}
          if (response.status === 429) {
            await cooldown(retryAfter);
            status.textContent = "";
            return;
          }
          if (!response.ok || !data || !data.ok) throw new Error(data && data.error ? data.error : "http_" + response.status);
          status.innerHTML = successHtml(form, data, email);
          status.classList.add("is-ok", "is-success");
          form.classList.add("is-sent");
          sent = true;
          try { status.focus({ preventScroll: true }); status.scrollIntoView({ block: "nearest" }); } catch (err) {}
        } catch (error) {
          status.textContent = error && error.message === "old_report_html"
            ? (form.getAttribute("data-old-report-error") || form.getAttribute("data-format-error") || form.getAttribute("data-error") || "This is an old report without embedded data. Download the current Diagnorium and create a new report.")
            : error && error.message === "bad_report_html"
              ? (form.getAttribute("data-format-error") || form.getAttribute("data-error") || "Could not read the report file. Choose a file saved by Diagnorium.")
              : (form.getAttribute("data-error") || "Could not send the report.");
          status.classList.add("is-error");
          if (window.console && console.warn) console.warn("Diagnorium report upload failed:", error.message);
        } finally {
          busy = false;
          submit.disabled = false;
          submit.textContent = original;
          if (sent) form.classList.add("is-sent");
        }
      });
    })(forms[i]);
  }
})();
