package com.zzy.finsight.component.filing;

import com.zzy.finsight.service.impl.FilingServiceImpl;
import org.junit.jupiter.api.Test;
import org.springframework.http.HttpStatus;
import org.springframework.mock.web.MockMultipartFile;
import org.springframework.web.multipart.MultipartFile;
import org.springframework.web.server.ResponseStatusException;

import java.io.IOException;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;
import static org.mockito.Mockito.*;

/** 校验上传并发名额、异常回收、文件体积和草稿限长。 */
class DocumentVerificationTest {
    private final FilingServiceImpl service = new FilingServiceImpl(null, null);
    private final MultipartFile bad = new MockMultipartFile("file", new byte[]{1});

    @Test
    void rejectsOversizeFilesBeforeReadingBytes() throws IOException {
        MultipartFile large = mock(MultipartFile.class);
        when(large.getSize()).thenReturn(20L * 1024 * 1024 + 1);
        expect(large, "", HttpStatus.PAYLOAD_TOO_LARGE);
        verify(large, never()).getBytes();
        expect(new MockMultipartFile("file", new byte[0]), "", HttpStatus.BAD_REQUEST);
        expect(bad, "字".repeat(2001), HttpStatus.BAD_REQUEST);
        expect(bad, "字".repeat(2000), HttpStatus.UNPROCESSABLE_ENTITY);
    }

    @Test
    void busyParsingRejectsAnotherRequestAndAlwaysReleasesPermits() throws Exception {
        var entered = new CountDownLatch(2);
        var release = new CountDownLatch(1);
        var ioError = mock(MultipartFile.class);
        when(ioError.getBytes()).thenAnswer(args -> {
            entered.countDown();
            if (!release.await(5, TimeUnit.SECONDS)) throw new IllegalStateException("未及时释放文件读取");
            throw new IOException("读取失败");
        });
        var pool = Executors.newFixedThreadPool(2);
        try {
            var first = pool.submit(() -> expect(ioError, "", HttpStatus.UNPROCESSABLE_ENTITY));
            var second = pool.submit(() -> expect(ioError, "", HttpStatus.UNPROCESSABLE_ENTITY));
            assertThat(entered.await(4, TimeUnit.SECONDS)).isTrue();
            expect(bad, "", HttpStatus.TOO_MANY_REQUESTS);
            release.countDown();
            first.get(3, TimeUnit.SECONDS);
            second.get(3, TimeUnit.SECONDS);
            for (int i = 0; i < 4; i++) expect(bad, "", HttpStatus.UNPROCESSABLE_ENTITY);
        } finally {
            release.countDown();
            pool.shutdownNow();
        }
    }

    private void expect(MultipartFile upload, String draft, HttpStatus status) {
        assertThatThrownBy(() -> service.document(upload, draft))
                .isInstanceOfSatisfying(ResponseStatusException.class, e -> assertThat(e.getStatusCode()).isEqualTo(status));
    }
}
