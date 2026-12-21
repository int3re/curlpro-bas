// Optional Qt 5.6 adapter for Studio 31.3.4 x64. Keep Qt out of BAS's loader
// probe and out of compiled / non-recording scripts.
#include <QtCore/QJsonDocument>
#include <QtCore/QJsonObject>
#include <QtCore/QMetaType>
#include <QtCore/QPointer>
#include <QtCore/QEvent>
#include <QtWidgets/QApplication>
#include <QtWidgets/QWidget>
#include <memory>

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

QWidget *sniffer() {
    // All QWidget access is confined to the GUI thread.
    static QPointer<QWidget> current;
    if (!current) {
        for (auto *w : QApplication::allWidgets()) {
            if (w->inherits("HttpSniffer") &&
                w->metaObject()->indexOfSlot("NewSnifferReport(SnifferReport)") >= 0) {
                current = w;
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
