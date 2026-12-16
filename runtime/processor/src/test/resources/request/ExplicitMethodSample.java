import io.github.jinganix.webpb.processor.model.FooRequest;
import io.github.jinganix.webpb.runtime.mvc.WebpbRequestMapping;
import org.springframework.web.bind.annotation.RequestMethod;

public class ExplicitMethodSample {
    @WebpbRequestMapping(method = RequestMethod.POST)
    void sample(FooRequest request) {
    }
}
