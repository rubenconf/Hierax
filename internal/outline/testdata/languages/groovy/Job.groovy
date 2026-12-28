package other

import static shop.Tools.check
import shop.Rates

class Job {
    def run(x) {
        check(x)
        describe(x)
        roundUp(x)
    }
}
