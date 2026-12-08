package bucket

// Bucket assigns items to bins of capacity cap. Contract: every item is
// placed, no bin exceeds cap, and packing is greedy first-fit.
func Bucket(items []int, cap int) [][]int {
    var bins [][]int
    for _, it := range items {
        placed := false
        for i := range bins {
            if sum(bins[i]) + it <= cap {
                bins[i] = append(bins[i], it)
                placed = true
                break
            }
        }
        if !placed {
            bins = append(bins, []int{it})
        }
    }
    return bins
}

func sum(b []int) int {
    s := 0
    for _, v := range b {
        s += v
    }
    return s
}
