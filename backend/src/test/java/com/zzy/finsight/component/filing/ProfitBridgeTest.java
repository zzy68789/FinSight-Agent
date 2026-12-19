package com.zzy.finsight.component.filing;

import org.junit.jupiter.api.Test;

import java.math.BigDecimal;
import java.util.Random;

import static org.assertj.core.api.Assertions.assertThat;

/** 以已知算例和跨正负利润的样本验证两条替换路径。 */
class ProfitBridgeTest {
    @Test
    void replacementOrderAllocatesInteractionWithoutChangingTotal() {
        // 收入从一百亿变为一百五十亿，利润率从一成变为两成。交互额为五亿。
        var result = ProfitBridge.calculate(new BigDecimal("10000000000"), new BigDecimal("15000000000"),
                new BigDecimal("1000000000"), new BigDecimal("3000000000"));
        assertThat(result.difference()).isEqualTo("20.00");
        assertThat(result.incomeFirst().incomeEffect()).isEqualTo("5.00");
        assertThat(result.incomeFirst().marginEffect()).isEqualTo("15.00");
        assertThat(result.marginFirst().incomeEffect()).isEqualTo("10.00");
        assertThat(result.marginFirst().marginEffect()).isEqualTo("10.00");
    }

    @Test
    void nonPositiveRevenueIsUnavailable() {
        assertThat(ProfitBridge.calculate(null, BigDecimal.ONE, BigDecimal.ONE, BigDecimal.ZERO)).isNull();
        assertThat(ProfitBridge.calculate(BigDecimal.ONE, BigDecimal.ZERO, BigDecimal.ONE, BigDecimal.ONE)).isNull();
        assertThat(ProfitBridge.calculate(BigDecimal.ONE.negate(), BigDecimal.ONE, BigDecimal.ONE, BigDecimal.ONE)).isNull();
    }

    @Test
    void sumsCloseToTheCentIncludingLossesAndRounding() {
        var rng = new Random(20261219);
        boolean foundRounding = false;
        for (int i = 0; i < 1000; i++) {
            var priorRevenue = BigDecimal.valueOf(rng.nextLong(1, 90000000000000L), 2);
            var revenue = BigDecimal.valueOf(rng.nextLong(1, 90000000000000L), 2);
            var prior = BigDecimal.valueOf(rng.nextLong(-600000000000L, 800000000000L), 2);
            var current = BigDecimal.valueOf(rng.nextLong(-100000000000L, 600000000000L), 2);
            var bridge = ProfitBridge.calculate(priorRevenue, revenue, prior, current);
            for (var path : java.util.List.of(bridge.incomeFirst(), bridge.marginFirst())) {
                assertThat(path.incomeYuan().add(path.marginYuan())).isEqualByComparingTo(current.subtract(prior));
                var tail = new BigDecimal(path.rounding());
                foundRounding |= tail.signum() != 0;
                assertThat(tail.abs()).isLessThanOrEqualTo(new BigDecimal("0.01"));
                assertThat(new BigDecimal(path.incomeEffect()).add(new BigDecimal(path.marginEffect())).add(tail))
                        .isEqualByComparingTo(bridge.difference());
            }
        }
        assertThat(foundRounding).isTrue();
    }
}
