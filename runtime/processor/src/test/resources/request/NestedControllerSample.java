import io.github.jinganix.webpb.processor.model.FooRequest;
import io.github.jinganix.webpb.runtime.mvc.WebpbRequestMapping;

public class NestedControllerSample {

    public static class Inner {

        @WebpbRequestMapping
        void sample(FooRequest request) {
        }
    }
}
