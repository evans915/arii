package app.arii;

import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.view.HapticFeedbackConstants;

import com.getcapacitor.JSObject;
import com.getcapacitor.Plugin;
import com.getcapacitor.PluginCall;
import com.getcapacitor.PluginMethod;
import com.getcapacitor.annotation.CapacitorPlugin;

import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import app.arii.core.mobile.EventSink;
import app.arii.core.mobile.Mobile;

@CapacitorPlugin(name = "Arii")
public class AriiPlugin extends Plugin {
    // Leave has to run while a Join is still blocked.
    private final ExecutorService calls = Executors.newCachedThreadPool();
    private volatile String startError;

    @Override
    public void load() {
        try {
            Mobile.start(getContext().getFilesDir().getAbsolutePath(), new EventSink() {
                @Override
                public void onEvent(String name, String data) {
                    JSObject ev = new JSObject();
                    ev.put("name", name);
                    ev.put("data", data);
                    notifyListeners("event", ev);
                }
            });
        } catch (Exception e) {
            startError = e.getMessage();
        }
    }

    @PluginMethod
    public void call(final PluginCall call) {
        final String method = call.getString("method", "");
        final String args = call.getString("args", "[]");
        if (startError != null) {
            call.reject("arii failed to start: " + startError);
            return;
        }
        calls.execute(() -> {
            try {
                JSObject ret = new JSObject();
                ret.put("result", Mobile.call(method, args));
                call.resolve(ret);
            } catch (Exception e) {
                call.reject(e.getMessage() != null ? e.getMessage() : e.toString());
            }
        });
    }

    @PluginMethod
    public void copyText(PluginCall call) {
        ClipboardManager cm = (ClipboardManager) getContext().getSystemService(Context.CLIPBOARD_SERVICE);
        if (cm == null) {
            call.reject("clipboard unavailable");
            return;
        }
        cm.setPrimaryClip(ClipData.newPlainText("arii", call.getString("text", "")));
        call.resolve();
    }

    @PluginMethod
    public void haptic(final PluginCall call) {
        getActivity().runOnUiThread(() -> {
            getBridge().getWebView().performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY);
            call.resolve();
        });
    }

    @Override
    protected void handleOnNewIntent(Intent intent) {
        // Opening from recents sends the old intent again.
        boolean repeat = (intent.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0;
        if (Intent.ACTION_VIEW.equals(intent.getAction()) && intent.getData() != null && !repeat) {
            Mobile.openLink(intent.getDataString());
            intent.setData(null);
        }
    }

    @Override
    protected void handleOnPause() {
        Mobile.pause();
    }

    @Override
    protected void handleOnResume() {
        Mobile.resume();
    }

    @Override
    protected void handleOnDestroy() {
        Mobile.stop();
        calls.shutdown();
    }
}
