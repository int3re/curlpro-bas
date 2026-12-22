// Optional Qt 5.6 adapter for Studio 31.3.4 x64. Keep Qt out of BAS's loader
// probe and out of compiled / non-recording scripts.
#include <QtCore/QJsonDocument>
#include <QtCore/QJsonObject>
#include <QtCore/QJsonArray>
#include <QtCore/QMetaType>
#include <QtCore/QPointer>
#include <QtCore/QEvent>
#include <QtWidgets/QApplication>
#include <QtWidgets/QWidget>
#include <QtWidgets/QPlainTextEdit>
#include <QtWidgets/QLineEdit>
#include <QtWidgets/QPushButton>
#include <QtWidgets/QCheckBox>
#include <QtWidgets/QBoxLayout>
#include <QtGui/QClipboard>
#include <QtGui/QTextCursor>
#include <memory>
#include <cstdio>

namespace {
// BAS owns construction/destruction, including the preview state added after
// SentData and ReceivedData in the Studio 31.3.4 version of ihttpclient.h.
struct Report {
    int id;
    QString method, url;
    bool finished;
    int status, sentBytes, receivedBytes;
    QString mime, sentHeaders;
    QByteArray sentData, receivedData;
    unsigned char preview[32];
    QString receivedHeaders;
};
static_assert(sizeof(Report) == 112, "Studio 31.3.4 x64 only");

#ifdef CURLPRO_PANEL_DIAGNOSTICS
void inspectViewer(QWidget *widget) {
    // Development build only: record widget structure, never HTTP contents.
    QJsonArray tree;
    for (auto *child : widget->findChildren<QWidget *>()) {
        auto *parent = child->parentWidget();
        auto *layout = parent ? parent->layout() : nullptr;
        QJsonObject row;
        row["name"] = child->objectName();
        row["class"] = QString::fromLatin1(child->metaObject()->className());
        row["parent"] = parent ? parent->objectName() : QString();
        row["parentLayout"] = layout ? QString::fromLatin1(layout->metaObject()->className()) : QString();
        row["hidden"] = child->isHidden();
        row["width"] = child->width();
        row["height"] = child->height();
        tree.append(row);
    }
    const auto path = QCoreApplication::applicationDirPath() + "/custom/CurlPro/panel-widget-tree.json";
    auto *file = _wfopen(reinterpret_cast<const wchar_t *>(path.utf16()), L"wb");
    if (file) {
        auto data = QJsonDocument(tree).toJson();
        fwrite(data.constData(), 1, data.size(), file);
        fclose(file);
    }
}
#endif

void improveViewer(QWidget *widget) {
    for (const char *name : {"SentText", "ReceivedText"}) {
        auto *edit = widget->findChild<QPlainTextEdit *>(name);
        if (!edit) continue;
        const auto barName = QString::fromLatin1(name) + "CurlProTools";
        if (auto *existing = edit->parentWidget()->findChild<QWidget *>(barName)) {
            existing->show();
            continue;
        }
        auto *layout = qobject_cast<QVBoxLayout *>(edit->parentWidget()->layout());
        if (!layout) continue;
        edit->setLineWrapMode(QPlainTextEdit::WidgetWidth);
        edit->setWordWrapMode(QTextOption::WrapAnywhere);
        auto *bar = new QWidget(edit->parentWidget());
        bar->setObjectName(barName);
        auto *tools = new QHBoxLayout(bar);
        tools->setContentsMargins(0, 0, 0, 0);
        auto *search = new QLineEdit(bar);
        search->setObjectName("CurlProSearch");
        search->setPlaceholderText(QString::fromUtf8("Поиск в заголовках и теле"));
        auto *next = new QPushButton(QString::fromUtf8("Далее"), bar);
        next->setObjectName("CurlProFindNext");
        auto *copy = new QPushButton(QString::fromUtf8("Копировать всё"), bar);
        copy->setObjectName("CurlProCopyAll");
        auto *wrap = new QCheckBox(QString::fromUtf8("Перенос"), bar);
        wrap->setObjectName("CurlProWrap");
        wrap->setChecked(true);
        tools->addWidget(search, 1);
        tools->addWidget(next);
        tools->addWidget(copy);
        tools->addWidget(wrap);
        layout->insertWidget(0, bar);
        bar->show();
        auto find = [edit, search]() {
            if (search->text().isEmpty()) return;
            if (!edit->find(search->text())) {
                edit->moveCursor(QTextCursor::Start);
                edit->find(search->text());
            }
        };
        QObject::connect(search, &QLineEdit::returnPressed, edit, find);
        QObject::connect(next, &QPushButton::clicked, edit, find);
        QObject::connect(copy, &QPushButton::clicked, edit, [edit]() {
            QApplication::clipboard()->setText(edit->toPlainText());
        });
        QObject::connect(wrap, &QCheckBox::toggled, edit, [edit](bool enabled) {
            edit->setLineWrapMode(enabled ? QPlainTextEdit::WidgetWidth : QPlainTextEdit::NoWrap);
        });
    }
}

QWidget *sniffer() {
    // All QWidget access is confined to the GUI thread.
    static QPointer<QWidget> current;
    if (!current) {
        for (auto *w : QApplication::allWidgets()) {
            if (w->inherits("HttpSniffer") &&
                w->metaObject()->indexOfSlot("NewSnifferReport(SnifferReport)") >= 0) {
                current = w;
                improveViewer(w);
                break;
            }
        }
    }
    return current.data();
}

void deliver(const QByteArray &json) {
    const int type = QMetaType::type("SnifferReport");
    if (!type || QMetaType::sizeOf(type) != sizeof(Report)) return;
    auto *widget = sniffer();
    if (!widget) return;
    auto data = QJsonDocument::fromJson(json).object();
    if (data.isEmpty()) return;
    auto release = [type](Report *ptr) { QMetaType::destroy(type, ptr); };
    std::unique_ptr<Report, decltype(release)> r(static_cast<Report *>(QMetaType::create(type)), release);
    if (!r) return;
    // Negative IDs keep our rows separate from BAS's built-in HTTP client.
    static int sequence = 0;
    if (sequence == INT_MIN) sequence = 0;
    r->id = --sequence;
    r->method = data.value("Method").toString();
    r->url = data.value("URL").toString();
    r->finished = true;
    r->status = data.value("Status").toInt();
    r->sentBytes = data.value("SentBytes").toInt();
    r->receivedBytes = data.value("ReceivedBytes").toInt();
    r->mime = data.value("Mime").toString();
    r->sentHeaders = data.value("SentHeaders").toString();
    r->receivedHeaders = data.value("ReceivedHeaders").toString();
    const QString sent = data.value("SentData").toString();
    const QString received = data.value("ReceivedData").toString();
    r->sentData = QByteArray::fromBase64(QStringRef(&sent).toLatin1());
    r->receivedData = QByteArray::fromBase64(QStringRef(&received).toLatin1());
    QMetaObject::invokeMethod(widget, "NewSnifferReport", Qt::DirectConnection,
                              QGenericArgument("SnifferReport", r.get()));
    improveViewer(widget);
#ifdef CURLPRO_PANEL_DIAGNOSTICS
    inspectViewer(widget);
#endif
}

// A Go worker thread may have no Qt event dispatcher. Post directly to the
// application's queue, without creating a timer on the sending thread.
struct RowEvent final : QEvent {
    QByteArray json;
    static Type kind() {
        static const Type type = static_cast<Type>(registerEventType());
        return type;
    }
    RowEvent(const char *data, int length) : QEvent(kind()), json(data, length) {}
};

class Receiver final : public QObject {
    bool event(QEvent *event) override {
        if (event->type() != RowEvent::kind()) return QObject::event(event);
        try {
            if (!QCoreApplication::closingDown())
                deliver(static_cast<RowEvent *>(event)->json);
        } catch (...) { /* Reporting cannot interrupt playback. */ }
        return true;
    }
public:
    Receiver() {
        moveToThread(qApp->thread());
        connect(qApp, &QObject::destroyed, this, &QObject::deleteLater);
    }
};
}

extern "C" __declspec(dllexport) void Submit(const char *data, int length) noexcept {
    try {
        if (!qApp || QCoreApplication::closingDown() || qstrcmp(qVersion(), "5.6.0") ||
            !QCoreApplication::applicationDirPath().endsWith("/31.3.4")) return;
        // The Go buffer expires at return. Only owned bytes cross threads.
        static Receiver *receiver = new Receiver;
        QCoreApplication::postEvent(receiver, new RowEvent(data, length));
    } catch (...) { /* Optional display only. */ }
}
