import io.github.jinganix.webpb.processor.model.NoMethodRequest;
import io.github.jinganix.webpb.runtime.mvc.WebpbRequestMapping;

public class NoMethodSample {

    @WebpbRequestMapping
    void sample(NoMethodRequest request) {
    }
}
