// Optional Qt 5.6 adapter for Studio 31.3.4 x64. Keep Qt out of BAS's loader
// probe and out of compiled / non-recording scripts.
#include <QtCore/QJsonDocument>
#include <QtCore/QJsonObject>
#include <QtCore/QJsonArray>
#include <QtCore/QMetaType>
#include <QtCore/QPointer>
#include <QtCore/QEvent>
#include <QtCore/QVariant>
#include <QtWidgets/QApplication>
#include <QtWidgets/QWidget>
#include <QtWidgets/QPlainTextEdit>
#include <QtWidgets/QLineEdit>
#include <QtWidgets/QPushButton>
#include <QtWidgets/QCheckBox>
#include <QtWidgets/QTableWidget>
#include <QtWidgets/QLabel>
#include <QtWidgets/QBoxLayout>
#include <QtGui/QClipboard>
#include <QtGui/QDesktopServices>
#include <QtCore/QUrl>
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

// Attach the source bytes to the native row. QByteArray shares storage with
// the report and BAS drops the reference when the row is removed. No second
// persistent log, disk cache or URL-based lookup (many rows share a URL).
enum { SentRole = Qt::UserRole + 711, ReceivedRole = SentRole + 4 };

struct BodyView : QWidget {
    QPlainTextEdit *edit;
    QPointer<QTableWidget> table;
    int role;
    QPushButton *back, *forward;
    QLabel *position;
    QString text;
    int offset = 0;
    int pageIndex = 0;
    int selected = 0;
    static constexpr int pageSize = 65536;

    BodyView(QPlainTextEdit *target, QTableWidget *requests, int dataRole)
        : QWidget(target->parentWidget()), edit(target), table(requests), role(dataRole) {
        back = new QPushButton(QString::fromUtf8("‹"), this);
        forward = new QPushButton(QString::fromUtf8("›"), this);
        position = new QLabel(this);
        back->setFixedWidth(26);
        forward->setFixedWidth(26);
        back->setToolTip(QString::fromUtf8("Предыдущая страница"));
        forward->setToolTip(QString::fromUtf8("Следующая страница"));
        connect(back, &QPushButton::clicked, this, [this]() { showPage(pageIndex - 1); });
        connect(forward, &QPushButton::clicked, this, [this]() { showPage(pageIndex + 1); });
        if (table) {
            connect(requests, &QTableWidget::currentCellChanged, this, [this]() { refresh(); });
        }
        pages(false);
    }

    void pages(bool visible) {
        back->setVisible(visible);
        forward->setVisible(visible);
        position->setVisible(visible);
    }

    void refresh() {
        auto *item = table ? table->item(table->currentRow(), 0) : nullptr;
        load(item);
    }

    void load(QTableWidgetItem *item) {
        const int id = item ? item->data(role).toInt() : 0;
        if (!id) {
            selected = offset = pageIndex = 0;
            text.clear();
            pages(false);
            return;
        }
        if (selected != id) {
            selected = id;
            pageIndex = 0;
            const auto body = item->data(role + 1).toByteArray();
            text = item->data(role + 2).toString() + "\n\n";
            if (item->data(role + 3).toBool()) {
                text += QString::fromUtf8("Двоичные данные · Base64\n");
                text += QString::fromLatin1(body.toBase64());
            } else {
                text += QString::fromUtf8(body.constData(), body.size());
            }
            // QTextDocument normalizes block separators. Match cursor offsets.
            text.replace("\r\n", "\n").replace('\r','\n');
        }
        showPage(pageIndex);
    }

    int boundary(int index) const {
        int pos = qMin(index * pageSize, text.size());
        if (pos < text.size() && text.at(pos).isLowSurrogate()) --pos;
        return pos;
    }

    void showPage(int index, int through = 0) {
        const int count = qMax(1, (text.size() + pageSize - 1) / pageSize);
        pageIndex = qBound(0, index, count - 1);
        offset = boundary(pageIndex);
        int end = qMax(boundary(pageIndex + 1), through);
        const QString page = text.mid(offset, end - offset);
        if (edit->toPlainText() != page) edit->setPlainText(page);
        pages(text.size() > pageSize);
        position->setText(QString::number(pageIndex + 1) + "/" + QString::number(count));
        back->setEnabled(pageIndex > 0);
        forward->setEnabled(pageIndex + 1 < count);
    }

    void findNext(const QString &term) {
        if (term.isEmpty()) return;
        if (!selected) {
            if (!edit->find(term)) {
                edit->moveCursor(QTextCursor::Start);
                edit->find(term);
            }
            return;
        }
        int hit = text.indexOf(term, offset + edit->textCursor().selectionEnd(), Qt::CaseInsensitive);
        if (hit < 0) hit = text.indexOf(term, 0, Qt::CaseInsensitive);
        if (hit < 0) return;
        int index = hit / pageSize;
        if (hit >= boundary(index + 1)) ++index;
        showPage(index, hit + term.size());
        auto cursor = edit->textCursor();
        cursor.setPosition(hit - offset);
        cursor.setPosition(hit - offset + term.size(), QTextCursor::KeepAnchor);
        edit->setTextCursor(cursor);
        edit->ensureCursorVisible();
    }
};

#ifdef CURLPRO_PANEL_DIAGNOSTICS
// Test builds only. Probe loopback rows without logging headers, URLs or
// payloads. Only the dedicated duplex fixture drives Studio's own selection.
void inspectFixture(const Report &r, QTableWidgetItem *item, QWidget *widget) {
    QString test;
    if (r.url == "http://127.0.0.1:18762/echo?trace=duplex") test = "duplex";
    for (const char *name : {"trace-text", "trace-binary", "trace-retry", "ws-refused", "ws-trace"}) {
        if (r.url == QString("http://127.0.0.1:18762/") + name ||
            r.url == QString("ws://127.0.0.1:18762/") + name ||
            r.url == QString("wss://127.0.0.1:18763/") + name) test = name;
    }
    if (test.isEmpty()) return;
    QJsonObject result;
    result["test"] = test;
    result["method"] = r.method;
    result["status"] = r.status;
    result["sent"] = r.sentData.size();
    result["received"] = r.receivedData.size();
    result["retry"] = r.receivedHeaders.contains("retry-status");
    result["stored"] = item && (r.sentData.isEmpty() || item->data(SentRole+1).toByteArray() == r.sentData)
        && (r.receivedData.isEmpty() || item->data(ReceivedRole+1).toByteArray() == r.receivedData);
    if (item && test == "duplex") {
        auto *table = item->tableWidget();
        table->setCurrentCell(item->row(), 0);
        table->cellClicked(item->row(), 0);
        for (const char *name : {"SentText", "ReceivedText"}) {
            auto *bar = static_cast<BodyView *>(widget->findChild<QWidget *>(QString(name) + "CurlProTools111"));
            if (!bar) continue;
            result[QString(name) + "First"] = bar->selected == r.id && bar->pageIndex == 0 &&
                bar->edit->toPlainText().size() == BodyView::pageSize;
            bar->findNext("|duplex-end");
            result[QString(name) + "Search"] = bar->pageIndex == 1 &&
                bar->edit->textCursor().selectedText() == "|duplex-end";
            bar->back->click();
            result[QString(name) + "Back"] = bar->pageIndex == 0 && bar->forward->isEnabled();
        }
    }
    if (item && r.receivedData.size() > BodyView::pageSize) {
        QWidget host;
        QPlainTextEdit edit(&host);
        BodyView view(&edit, nullptr, ReceivedRole);
        view.load(item);
        const QString end = test == "trace-text" ? QString::fromUtf8("|Привет|end") :
            test == "trace-binary" ? QString("QkFTMTEx") : test == "duplex" ? QString("|duplex-end") : QString("|attempt-");
        view.findNext(end);
        result["search"] = view.pageIndex > 0 && edit.textCursor().selectedText() == end;
        view.showPage(0);
        QString all = edit.toPlainText();
        for (int step = 0; step < 8 && view.forward->isEnabled(); ++step) {
            view.forward->click();
            all += edit.toPlainText();
        }
        result["complete"] = all == view.text && all.contains(end);
        result["pages"] = view.pageIndex + 1;
    }
    const auto path = QCoreApplication::applicationDirPath() + "/custom/CurlPro/panel-fixture.jsonl";
    if (auto *file = _wfopen(reinterpret_cast<const wchar_t *>(path.utf16()), L"ab")) {
        auto line = QJsonDocument(result).toJson(QJsonDocument::Compact) + '\n';
        fwrite(line.constData(), 1, line.size(), file);
        fclose(file);
    }
}
#endif

void improveViewer(QWidget *widget) {
    auto *requests = widget->findChild<QTableWidget *>("Requests");
    for (const char *name : {"SentText", "ReceivedText"}) {
        auto *edit = widget->findChild<QPlainTextEdit *>(name);
        if (!edit) continue;
        const auto barName = QString::fromLatin1(name) + "CurlProTools111";
        if (auto *existing = edit->parentWidget()->findChild<QWidget *>(barName)) {
            existing->show();
            static_cast<BodyView *>(existing)->refresh();
            continue;
        }
        auto *layout = qobject_cast<QVBoxLayout *>(edit->parentWidget()->layout());
        if (!layout) continue;
        edit->setLineWrapMode(QPlainTextEdit::WidgetWidth);
        edit->setWordWrapMode(QTextOption::WrapAnywhere);
        auto *bar = new BodyView(edit, requests, name[0] == 'S' ? SentRole : ReceivedRole);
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
        tools->addWidget(bar->back);
        tools->addWidget(bar->position);
        tools->addWidget(bar->forward);
        tools->addWidget(copy);
        tools->addWidget(wrap);
        auto *monitor = new QPushButton(QString::fromUtf8("Обзор"), bar);
        monitor->setObjectName("CurlProDashboard");
        monitor->setToolTip(QString::fromUtf8("Фильтры, сравнение, JSON, HEX и статистика"));
        monitor->hide();
        tools->addWidget(monitor);
        QObject::connect(monitor, &QPushButton::clicked, bar, [monitor]() {
            const QUrl url(monitor->property("cpDashboard").toString());
            if (url.scheme()=="http" && url.host()=="127.0.0.1" && url.port()>0 && url.userInfo().isEmpty())
                QDesktopServices::openUrl(url);
        });
        layout->insertWidget(0, bar);
        bar->show();
        bar->refresh();
        auto find = [bar, search]() { bar->findNext(search->text()); };
        QObject::connect(search, &QLineEdit::returnPressed, bar, find);
        QObject::connect(next, &QPushButton::clicked, bar, find);
        QObject::connect(copy, &QPushButton::clicked, bar, [bar, edit]() {
            QApplication::clipboard()->setText(bar->selected ? bar->text : edit->toPlainText());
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

void deliver(const QByteArray &json, const QByteArray &sent, const QByteArray &received) {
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
    r->sentData = sent;
    r->receivedData = received;
    auto *table = widget->findChild<QTableWidget *>("Requests");
    const int before = table ? table->rowCount() : 0;
    if (!QMetaObject::invokeMethod(widget, "NewSnifferReport", Qt::DirectConnection,
                                  QGenericArgument("SnifferReport", r.get()))) return;
    // Saving logs may be disabled. Never attach bytes to an earlier row.
    if (table && table->rowCount() == before + 1) {
        if (auto *item = table->item(before, 0)) {
            auto store = [item, id = r->id](int role, const QByteArray &body, const QString &headers, bool binary) {
                if (body.isEmpty()) return;
                item->setData(role + 1, body);
                item->setData(role + 2, headers);
                item->setData(role + 3, binary);
                item->setData(role, id);
            };
            store(SentRole, sent, r->sentHeaders, data.value("SentBinary").toBool());
            store(ReceivedRole, received, r->receivedHeaders, data.value("ReceivedBinary").toBool());
        }
    }
    improveViewer(widget);
    const auto link=data.value("Dashboard").toString();
    for (auto *button : widget->findChildren<QPushButton *>("CurlProDashboard")) {
        button->setProperty("cpDashboard", link);
        button->setVisible(!link.isEmpty());
    }
#ifdef CURLPRO_PANEL_DIAGNOSTICS
    inspectViewer(widget);
    inspectFixture(*r, table && table->rowCount() == before + 1 ? table->item(before, 0) : nullptr, widget);
#endif
}

// A Go worker thread may have no Qt event dispatcher. Post directly to the
// application's queue, without creating a timer on the sending thread.
struct RowEvent final : QEvent {
    QByteArray json, sent, received;
    static Type kind() {
        static const Type type = static_cast<Type>(registerEventType());
        return type;
    }
    RowEvent(const char *data, int length, const char *out, int outSize, const char *in, int inSize)
        : QEvent(kind()), json(data, length), sent(out, outSize), received(in, inSize) {}
};

class Receiver final : public QObject {
    bool event(QEvent *event) override {
        if (event->type() != RowEvent::kind()) return QObject::event(event);
        try {
            auto *row = static_cast<RowEvent *>(event);
            if (!QCoreApplication::closingDown())
                deliver(row->json, row->sent, row->received);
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

extern "C" __declspec(dllexport) void SubmitV2(const char *data, int length,
    const char *out, int outSize, const char *in, int inSize) noexcept {
    try {
        if (!qApp || QCoreApplication::closingDown() || qstrcmp(qVersion(), "5.6.0") ||
            !QCoreApplication::applicationDirPath().endsWith("/31.3.4")) return;
        // The Go buffer expires at return. Only owned bytes cross threads.
        static Receiver *receiver = new Receiver;
        QCoreApplication::postEvent(receiver, new RowEvent(data, length, out, outSize, in, inSize));
    } catch (...) { /* Optional display only. */ }
}
