import io.github.jinganix.webpb.processor.model.FooRequest;
import io.github.jinganix.webpb.processor.model.InheritedInterfaceRequest;
import io.github.jinganix.webpb.runtime.WebpbMessage;
import io.github.jinganix.webpb.runtime.mvc.WebpbRequestMapping;

public class MixedParamsSample {

    @WebpbRequestMapping
    void mixed(FooRequest request, String label, int count) {
    }

    @WebpbRequestMapping
    void inherited(InheritedInterfaceRequest request) {
    }

    @WebpbRequestMapping
    void direct(WebpbMessage request) {
    }
}
