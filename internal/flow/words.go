package flow

import (
	"slices"
	"strconv"
	"strings"
)

// LangNames are the languages of the fixed texts, in their own words.
var LangNames = map[string]string{"en": "English", "de": "Deutsch", "es": "Español", "bn": "বাংলা", "ar": "العربية"}

// Langs lists them in a fixed order.
var Langs = []string{"en", "de", "es", "bn", "ar"}

// Comma reports whether the language writes decimals after a comma.
func Comma(lang string) bool { return lang == "de" || lang == "es" }

// RTL reports whether the language runs from right to left.
func RTL(lang string) bool { return lang == "ar" }

// UInt writes a small number.
func UInt(n int) string { return strconv.Itoa(n) }

// UI gives a fixed text. {1} and {2} take the values.
func UI(lang, key string, with ...string) string {
	i := slices.Index(Langs, lang)
	if i < 0 {
		i = 0
	}
	s := ui[key][i]
	for n, w := range with {
		s = strings.ReplaceAll(s, "{"+strconv.Itoa(n+1)+"}", w)
	}
	return s
}

var ui = map[string][5]string{
	"yes":             {"Yes", "Ja", "Sí", "হ্যাঁ", "نعم"},
	"no":              {"No", "Nein", "No", "না", "لا"},
	"begin":           {"Begin", "Beginnen", "Empezar", "শুরু করুন", "ابدأ"},
	"next":            {"Next", "Weiter", "Siguiente", "পরবর্তী", "التالي"},
	"back":            {"Back", "Zurück", "Atrás", "পেছনে", "رجوع"},
	"again":           {"Start again", "Neu beginnen", "Empezar de nuevo", "আবার শুরু করুন", "ابدأ من جديد"},
	"change":          {"Change", "Ändern", "Cambiar", "পরিবর্তন", "تغيير"},
	"optional":        {"optional", "freiwillig", "opcional", "ঐচ্ছিক", "اختياري"},
	"choose":          {"Choose", "Auswählen", "Elegir", "বেছে নিন", "اختر"},
	"step":            {"Page {1}", "Seite {1}", "Página {1}", "পৃষ্ঠা {1}", "صفحة {1}"},
	"must":            {"Please answer this question.", "Bitte beantworten Sie diese Frage.", "Responda a esta pregunta.", "এই প্রশ্নের উত্তর দিন।", "يرجى الإجابة عن هذا السؤال."},
	"one":             {"Give one answer only.", "Bitte nur eine Antwort geben.", "Dé solo una respuesta.", "শুধু একটি উত্তর দিন।", "أجب بإجابة واحدة فقط."},
	"pick":            {"Choose one of the answers shown.", "Bitte eine der gezeigten Antworten wählen.", "Elija una de las respuestas mostradas.", "দেখানো উত্তরগুলোর একটি বেছে নিন।", "اختر إحدى الإجابات المعروضة."},
	"long":            {"Write at most {1} characters.", "Bitte höchstens {1} Zeichen schreiben.", "Escriba como máximo {1} caracteres.", "সর্বোচ্চ {1}টি অক্ষর লিখুন।", "اكتب {1} حرفًا كحد أقصى."},
	"short":           {"Write at least {1} characters.", "Bitte mindestens {1} Zeichen schreiben.", "Escriba al menos {1} caracteres.", "কমপক্ষে {1}টি অক্ষর লিখুন।", "اكتب {1} أحرف على الأقل."},
	"oneline":         {"Write this in one line.", "Bitte in einer Zeile schreiben.", "Escríbalo en una sola línea.", "এক লাইনে লিখুন।", "اكتب ذلك في سطر واحد."},
	"email":           {"Write an address like name@example.com.", "Bitte eine Adresse wie name@example.com schreiben.", "Escriba una dirección como name@example.com.", "name@example.com এর মতো একটি ঠিকানা লিখুন।", "اكتب عنوانًا مثل name@example.com."},
	"number":          {"Write the number like {1}.", "Bitte die Zahl so schreiben: {1}.", "Escriba el número así: {1}.", "সংখ্যাটি এভাবে লিখুন: {1}।", "اكتب الرقم هكذا: {1}."},
	"least":           {"The smallest possible number is {1}.", "Die kleinste mögliche Zahl ist {1}.", "El número más pequeño posible es {1}.", "সবচেয়ে ছোট সংখ্যা {1}।", "أصغر رقم ممكن هو {1}."},
	"most":            {"The largest possible number is {1}.", "Die größte mögliche Zahl ist {1}.", "El número más grande posible es {1}.", "সবচেয়ে বড় সংখ্যা {1}।", "أكبر رقم ممكن هو {1}."},
	"whole":           {"Write a whole number.", "Bitte eine ganze Zahl schreiben.", "Escriba un número entero.", "একটি পূর্ণ সংখ্যা লিখুন।", "اكتب رقمًا صحيحًا."},
	"decimals":        {"Use at most {1} decimals.", "Bitte höchstens {1} Nachkommastellen.", "Use como máximo {1} decimales.", "দশমিকের পরে সর্বোচ্চ {1}টি অঙ্ক দিন।", "استخدم {1} منازل عشرية كحد أقصى."},
	"date":            {"Choose a day of the calendar.", "Bitte einen Tag aus dem Kalender wählen.", "Elija un día del calendario.", "ক্যালেন্ডার থেকে একটি দিন বেছে নিন।", "اختر يومًا من التقويم."},
	"dates":           {"Choose a day from {1} to {2}.", "Bitte einen Tag vom {1} bis {2} wählen.", "Elija un día del {1} al {2}.", "{1} থেকে {2} এর মধ্যে একটি দিন বেছে নিন।", "اختر يومًا من {1} إلى {2}."},
	"docbad":          {"This file cannot be read. Use a .txt, .md, .csv or .docx file of up to 2 MB.", "Diese Datei ist nicht lesbar. Möglich sind .txt, .md, .csv und .docx bis 2 MB.", "No se puede leer este archivo. Use .txt, .md, .csv o .docx de hasta 2 MB.", "এই ফাইলটি পড়া যাচ্ছে না। ২ মেগাবাইট পর্যন্ত .txt, .md, .csv বা .docx দিন।", "لا يمكن قراءة هذا الملف. استخدم ‎.txt أو ‎.md أو ‎.csv أو ‎.docx حتى 2 ميغابايت."},
	"doclong":         {"The document has more than 20,000 characters. Use a shorter one.", "Das Dokument hat mehr als 20.000 Zeichen. Bitte ein kürzeres verwenden.", "El documento tiene más de 20.000 caracteres. Use uno más corto.", "নথিতে ২০,০০০ এর বেশি অক্ষর আছে। ছোট একটি দিন।", "يحتوي المستند على أكثر من 20,000 حرف. استخدم مستندًا أقصر."},
	"filebad":         {"Use a PDF, PNG or JPG file of up to 2 MB.", "Möglich sind PDF, PNG und JPG bis 2 MB.", "Use un archivo PDF, PNG o JPG de hasta 2 MB.", "২ মেগাবাইট পর্যন্ত PDF, PNG বা JPG ফাইল দিন।", "استخدم ملف PDF أو PNG أو JPG حتى 2 ميغابايت."},
	"filehelp":        {"PDF, PNG or JPG, up to 2 MB", "PDF, PNG oder JPG, bis 2 MB", "PDF, PNG o JPG, hasta 2 MB", "PDF, PNG বা JPG, ২ মেগাবাইট পর্যন্ত", "PDF أو PNG أو JPG، حتى 2 ميغابايت"},
	"dochelp":         {".txt, .md, .csv or .docx, up to 2 MB. Only the words are kept.", ".txt, .md, .csv oder .docx, bis 2 MB. Nur die Wörter werden behalten.", ".txt, .md, .csv o .docx, hasta 2 MB. Solo se guardan las palabras.", ".txt, .md, .csv বা .docx, ২ মেগাবাইট পর্যন্ত। শুধু লেখা রাখা হয়।", "‎.txt أو ‎.md أو ‎.csv أو ‎.docx حتى 2 ميغابايت. تُحفظ الكلمات فقط."},
	"filehave":        {"Already there: {1}. Choose a file only to replace it.", "Schon da: {1}. Nur zum Ersetzen eine Datei wählen.", "Ya está: {1}. Elija un archivo solo para sustituirlo.", "আগেই আছে: {1}। বদলাতে চাইলে ফাইল বেছে নিন।", "موجود بالفعل: {1}. اختر ملفًا فقط لاستبداله."},
	"errors":          {"Please look at the marked answers.", "Bitte die markierten Antworten ansehen.", "Revise las respuestas marcadas.", "চিহ্নিত উত্তরগুলো দেখুন।", "يرجى مراجعة الإجابات المحددة."},
	"older":           {"These answers were changed in another window. This is the current state.", "Diese Antworten wurden in einem anderen Fenster geändert. Hier ist der aktuelle Stand.", "Estas respuestas se cambiaron en otra ventana. Este es el estado actual.", "উত্তরগুলো অন্য একটি উইন্ডোতে বদলানো হয়েছে। এটি বর্তমান অবস্থা।", "تم تغيير هذه الإجابات في نافذة أخرى. هذه هي الحالة الحالية."},
	"cleared":         {"A later answer depended on this one. Please give it again.", "Eine spätere Antwort hing davon ab. Bitte noch einmal beantworten.", "Una respuesta posterior dependía de esta. Respóndala de nuevo.", "পরের একটি উত্তর এর ওপর নির্ভর করত। আবার দিন।", "كانت إجابة لاحقة تعتمد على هذه. يرجى الإجابة عنها مجددًا."},
	"locked":          {"Your answers were passed on. To change something, start again.", "Ihre Antworten wurden weitergegeben. Für Änderungen bitte neu beginnen.", "Sus respuestas ya se enviaron. Para cambiar algo, empiece de nuevo.", "আপনার উত্তর পাঠানো হয়েছে। বদলাতে হলে আবার শুরু করুন।", "تم إرسال إجاباتك. لتغيير شيء ابدأ من جديد."},
	"working":         {"One moment. This page goes on by itself.", "Einen Moment. Diese Seite geht von selbst weiter.", "Un momento. Esta página continúa sola.", "একটু অপেক্ষা করুন। পৃষ্ঠাটি নিজেই এগোবে।", "لحظة من فضلك. ستتابع هذه الصفحة تلقائيًا."},
	"stuck":           {"This app cannot go on with these answers", "Mit diesen Antworten geht es nicht weiter", "La aplicación no puede continuar con estas respuestas", "এই উত্তরগুলো দিয়ে অ্যাপটি এগোতে পারছে না", "لا يمكن للتطبيق المتابعة بهذه الإجابات"},
	"stucktext":       {"Please check your answers, or ask the people who offer this app.", "Bitte prüfen Sie Ihre Antworten oder fragen Sie beim Anbieter nach.", "Revise sus respuestas o pregunte a quienes ofrecen esta aplicación.", "আপনার উত্তরগুলো দেখুন, অথবা যারা অ্যাপটি দেয় তাদের জিজ্ঞাসা করুন।", "راجع إجاباتك أو اسأل من يقدم هذا التطبيق."},
	"answers":         {"Your answers", "Ihre Antworten", "Sus respuestas", "আপনার উত্তর", "إجاباتك"},
	"copy":            {"Copy", "Kopieren", "Copiar", "কপি", "نسخ"},
	"copied":          {"Copied", "Kopiert", "Copiado", "কপি হয়েছে", "تم النسخ"},
	"print":           {"Print", "Drucken", "Imprimir", "প্রিন্ট", "طباعة"},
	"save":            {"Save as document", "Als Dokument speichern", "Guardar como documento", "নথি হিসেবে সংরক্ষণ", "حفظ كمستند"},
	"mail":            {"Send me the link", "Link an mich senden", "Enviarme el enlace", "লিংকটি আমাকে পাঠান", "أرسل لي الرابط"},
	"mailhelp":        {"The message contains the private link and nothing you wrote.", "Die Nachricht enthält den privaten Link und nichts von Ihren Angaben.", "El mensaje contiene el enlace privado y nada de lo que escribió.", "বার্তায় শুধু ব্যক্তিগত লিংক থাকে, আপনার লেখা কিছু থাকে না।", "تحتوي الرسالة على الرابط الخاص فقط ولا شيء مما كتبته."},
	"mailed":          {"The link is on its way.", "Der Link ist unterwegs.", "El enlace está en camino.", "লিংকটি পাঠানো হচ্ছে।", "الرابط في الطريق."},
	"mailmany":        {"No more messages can be sent from here today.", "Von hier sind heute keine weiteren Nachrichten möglich.", "Hoy no se pueden enviar más mensajes desde aquí.", "আজ এখান থেকে আর বার্তা পাঠানো যাবে না।", "لا يمكن إرسال مزيد من الرسائل من هنا اليوم."},
	"good":            {"Did this help?", "Hat das geholfen?", "¿Le ha servido?", "এটি কি কাজে লেগেছে?", "هل كان هذا مفيدًا؟"},
	"comment":         {"What was wrong or missing?", "Was war falsch oder fehlte?", "¿Qué estaba mal o faltaba?", "কী ভুল ছিল বা ছিল না?", "ما الخطأ أو الناقص؟"},
	"keepit":          {"My answers may be kept as an example for testing this app.", "Meine Antworten dürfen als Beispiel zum Prüfen dieser App behalten werden.", "Mis respuestas pueden guardarse como ejemplo para probar esta aplicación.", "অ্যাপটি পরীক্ষার উদাহরণ হিসেবে আমার উত্তর রাখা যাবে।", "يمكن الاحتفاظ بإجاباتي كمثال لاختبار هذا التطبيق."},
	"send":            {"Send", "Senden", "Enviar", "পাঠান", "إرسال"},
	"thanks":          {"Thank you.", "Vielen Dank.", "Gracias.", "ধন্যবাদ।", "شكرًا لك."},
	"delete":          {"Delete everything", "Alles löschen", "Borrar todo", "সব মুছুন", "حذف كل شيء"},
	"deletehelp":      {"Removes your answers, files and result at once. This cannot be undone.", "Entfernt Antworten, Dateien und Ergebnis sofort. Das lässt sich nicht rückgängig machen.", "Borra al instante sus respuestas, archivos y resultado. No se puede deshacer.", "আপনার উত্তর, ফাইল ও ফলাফল সঙ্গে সঙ্গে মুছে যায়। এটি ফেরানো যায় না।", "يحذف إجاباتك وملفاتك والنتيجة فورًا. لا يمكن التراجع عن ذلك."},
	"deleted":         {"Everything was deleted.", "Alles wurde gelöscht.", "Se ha borrado todo.", "সব মুছে ফেলা হয়েছে।", "تم حذف كل شيء."},
	"private":         {"Your private link", "Ihr privater Link", "Su enlace privado", "আপনার ব্যক্তিগত লিংক", "رابطك الخاص"},
	"privatehelp":     {"Keep it if you want to come back or delete everything. Whoever has it sees this page.", "Zum Zurückkommen oder Löschen aufheben. Wer ihn hat, sieht diese Seite.", "Guárdelo para volver o borrar todo. Quien lo tenga ve esta página.", "ফিরে আসতে বা সব মুছতে এটি রাখুন। যার কাছে থাকবে সে এই পৃষ্ঠা দেখবে।", "احتفظ به للعودة أو لحذف كل شيء. من يملكه يرى هذه الصفحة."},
	"until":           {"Kept until {1}", "Aufbewahrt bis {1}", "Se guarda hasta el {1}", "{1} পর্যন্ত রাখা হবে", "يُحفظ حتى {1}"},
	"stub":            {"Your answers are gone. Only the copy that you allowed as an example is left.", "Ihre Antworten sind gelöscht. Nur die Kopie, die Sie als Beispiel erlaubt haben, ist noch da.", "Sus respuestas ya no están. Solo queda la copia que permitió como ejemplo.", "আপনার উত্তর মুছে গেছে। শুধু আপনার অনুমতি দেওয়া উদাহরণের কপি আছে।", "اختفت إجاباتك. بقيت فقط النسخة التي سمحت بها كمثال."},
	"what":            {"What happens to your answers", "Was mit Ihren Antworten geschieht", "Qué pasa con sus respuestas", "আপনার উত্তর দিয়ে কী হয়", "ماذا يحدث لإجاباتك"},
	"see-nobody":      {"Nobody at {1} reads them.", "Niemand bei {1} liest sie.", "Nadie en {1} las lee.", "{1} এর কেউ এগুলো পড়ে না।", "لا أحد في {1} يقرؤها."},
	"see-manager":     {"Managers at {1} can read them.", "Leitende bei {1} können sie lesen.", "Los responsables de {1} pueden leerlas.", "{1} এর ব্যবস্থাপকরা এগুলো পড়তে পারেন।", "يمكن لمديري {1} قراءتها."},
	"see-editor":      {"The team of this app at {1} can read them.", "Das Team dieser App bei {1} kann sie lesen.", "El equipo de esta aplicación en {1} puede leerlas.", "{1} এর এই অ্যাপের দল এগুলো পড়তে পারে।", "يمكن لفريق هذا التطبيق في {1} قراءتها."},
	"days":            {"They are deleted after {1} days, or earlier by you.", "Sie werden nach {1} Tagen gelöscht, oder früher durch Sie.", "Se borran a los {1} días, o antes si usted quiere.", "{1} দিন পর মুছে যায়, অথবা আপনি আগে মুছতে পারেন।", "تُحذف بعد {1} يومًا، أو قبل ذلك بواسطتك."},
	"tomodel":         {"Some answers go to a language model service.", "Einige Antworten gehen an einen Sprachmodell-Dienst.", "Algunas respuestas van a un servicio de modelo de lenguaje.", "কিছু উত্তর একটি ভাষা মডেল সেবায় যায়।", "تذهب بعض الإجابات إلى خدمة نموذج لغوي."},
	"tosystem":        {"Some answers are passed on to: {1}", "Einige Antworten werden weitergegeben an: {1}", "Algunas respuestas se envían a: {1}", "কিছু উত্তর পাঠানো হয়: {1}", "تُرسل بعض الإجابات إلى: {1}"},
	"agree":           {"I agree", "Ich bin einverstanden", "Estoy de acuerdo", "আমি সম্মত", "أوافق"},
	"agreemust":       {"Please agree before you begin.", "Bitte stimmen Sie vor dem Beginn zu.", "Acepte antes de empezar.", "শুরু করার আগে সম্মতি দিন।", "يرجى الموافقة قبل البدء."},
	"full":            {"This app has reached its limit. Please come back later.", "Diese App hat ihre Grenze erreicht. Bitte kommen Sie später wieder.", "Esta aplicación ha llegado a su límite. Vuelva más tarde.", "অ্যাপটি তার সীমায় পৌঁছেছে। পরে আবার আসুন।", "وصل هذا التطبيق إلى حده. يرجى العودة لاحقًا."},
	"often":           {"You have started this app many times today. Please come back tomorrow.", "Sie haben diese App heute oft gestartet. Bitte kommen Sie morgen wieder.", "Hoy ha iniciado esta aplicación muchas veces. Vuelva mañana.", "আজ আপনি অ্যাপটি অনেকবার শুরু করেছেন। আগামীকাল আসুন।", "لقد بدأت هذا التطبيق مرات كثيرة اليوم. يرجى العودة غدًا."},
	"paused":          {"This app is taking a break", "Diese App macht eine Pause", "Esta aplicación está en pausa", "অ্যাপটি এখন বিরতিতে", "هذا التطبيق متوقف مؤقتًا"},
	"door-mail":       {"Enter your e-mail address. You get a code if it is on the list.", "Geben Sie Ihre E-Mail-Adresse ein. Steht sie auf der Liste, erhalten Sie einen Code.", "Escriba su correo. Si está en la lista, recibirá un código.", "আপনার ইমেইল ঠিকানা লিখুন। তালিকায় থাকলে একটি কোড পাবেন।", "اكتب بريدك الإلكتروني. إذا كان في القائمة فستصلك رمز."},
	"code":            {"Code from the message", "Code aus der Nachricht", "Código del mensaje", "বার্তার কোড", "الرمز من الرسالة"},
	"codebad":         {"This code is wrong or too old.", "Dieser Code ist falsch oder zu alt.", "El código es incorrecto o ha caducado.", "কোডটি ভুল বা পুরোনো।", "هذا الرمز خاطئ أو قديم."},
	"mailaddress":     {"E-mail address", "E-Mail-Adresse", "Correo electrónico", "ইমেইল ঠিকানা", "البريد الإلكتروني"},
	"language":        {"Language", "Sprache", "Idioma", "ভাষা", "اللغة"},
	"how-model":       {"Written by a language model. Check it before you rely on it.", "Von einem Sprachmodell geschrieben. Bitte prüfen, bevor Sie sich darauf verlassen.", "Escrito por un modelo de lenguaje. Compruébelo antes de fiarse.", "একটি ভাষা মডেলের লেখা। ভরসা করার আগে যাচাই করুন।", "كتبه نموذج لغوي. تحقق منه قبل الاعتماد عليه."},
	"how-words":       {"Prepared by fixed rules, without a language model.", "Nach festen Regeln erstellt, ohne Sprachmodell.", "Preparado con reglas fijas, sin modelo de lenguaje.", "নির্দিষ্ট নিয়মে তৈরি, ভাষা মডেল ছাড়া।", "أُعد وفق قواعد ثابتة دون نموذج لغوي."},
	"how-replacement": {"Another system did not answer. A replacement value was used.", "Ein anderes System hat nicht geantwortet. Ein Ersatzwert wurde verwendet.", "Otro sistema no respondió. Se usó un valor de reemplazo.", "অন্য একটি সিস্টেম উত্তর দেয়নি। বিকল্প মান ব্যবহার করা হয়েছে।", "لم يستجب نظام آخر. استُخدمت قيمة بديلة."},
	"wasnot":          {"This page does not exist", "Diese Seite gibt es nicht", "Esta página no existe", "এই পৃষ্ঠাটি নেই", "هذه الصفحة غير موجودة"},
	"wasnottext":      {"The link is wrong, or the answers were deleted.", "Der Link ist falsch, oder die Antworten wurden gelöscht.", "El enlace es incorrecto o las respuestas se borraron.", "লিংকটি ভুল, অথবা উত্তরগুলো মুছে ফেলা হয়েছে।", "الرابط خاطئ أو حُذفت الإجابات."},
	"trial":           {"Trial. Nothing is passed on and nothing is counted.", "Probelauf. Nichts wird weitergegeben oder gezählt.", "Prueba. No se envía ni se cuenta nada.", "পরীক্ষামূলক। কিছু পাঠানো বা গোনা হয় না।", "تجربة. لا يُرسل شيء ولا يُحتسب."},
}
