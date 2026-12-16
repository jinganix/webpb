import io.github.jinganix.webpb.processor.model.NoPathRequest;
import io.github.jinganix.webpb.runtime.mvc.WebpbRequestMapping;

public class NoPathSample {

    @WebpbRequestMapping
    void sample(NoPathRequest request) {
    }
}
