import Gate.UnicodeTable
import Gate.Types
import Gate.Core.Lower
import Gate.Core.Utf8
import Gate.Core.Glob
import Gate.Core.PathPolicy
import Gate.Core.Lexer
import Gate.Core.Aggregate
import Gate.Core.Wire
import Gate.Spec.Predicates
import Gate.Spec.Model
import Gate.Spec.Examples
import Gate.Proofs.Lower
import Gate.Proofs.Utf8
import Gate.Proofs.Glob
import Gate.Proofs.PathHelpers
import Gate.Proofs.Lexer
import Gate.Proofs.WireHelpers
import Gate.Proofs.L2
import Gate.Proofs.L4
import Gate.Proofs.L3

namespace Gate

/-- Top-level pure core entry point called by the I/O shim. -/
abbrev handleFrame := Core.handleFrame

end Gate
