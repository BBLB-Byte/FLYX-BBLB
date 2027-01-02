"""
Dashboard and navigation E2E tests for FLYX-BBLB.

The first-login password-change flow is tested separately from the normal
dashboard navigation because the default admin deliberately has no sidebar
until the forced password change is complete.
"""

import re

import pytest
from playwright.sync_api import Page, expect

from pages import LoginPage


@pytest.mark.e2e
class TestFirstLoginPasswordChange:
    """Default credentials must land on the forced password-change page."""

    def test_default_login_redirects_to_change_password(
        self, page: Page, frontend_url: str
    ):
        login_page = LoginPage(page, frontend_url)
        login_page.goto()

        assert login_page.username_input.is_visible()
        assert login_page.password_input.is_visible()
        login_page.username_input.fill("admin_user")
        login_page.password_input.fill("admin_user")
        login_page.login_button.click()

        expect(page).to_have_url(re.compile(r"/change-password$"))
        expect(page.get_by_role("heading", name="安全提醒")).to_be_visible()
        expect(
            page.locator('input[placeholder="请输入新用户名（至少3位）"]')
        ).to_be_visible()
        expect(
            page.locator('input[placeholder="请输入当前密码"]')
        ).to_be_visible()
        expect(
            page.get_by_role("button", name="立即修改账号密码")
        ).to_be_visible()


@pytest.mark.e2e
class TestDashboardNavigation:
    """Normal authenticated sessions use the current forwarding-only menu."""

    @pytest.fixture
    def authenticated_page(
        self, page: Page, frontend_url: str, api_client
    ) -> Page:
        response = api_client.login("admin_user", "admin_user")
        assert response["code"] == 0, f"API login failed: {response}"
        login_data = response["data"]

        # A default-password session would be redirected to change-password by
        # the login UI. Seed the same session the UI writes after a normal
        # login so the dashboard shell and navigation can be tested directly.
        page.goto(f"{frontend_url}/")
        page.evaluate(
            """({ token, roleId, name }) => {
                localStorage.setItem("token", token);
                localStorage.setItem("role_id", String(roleId));
                localStorage.setItem("name", name);
                localStorage.setItem("admin", roleId === 0 ? "true" : "false");
            }""",
            {
                "token": login_data["token"],
                "roleId": login_data["role_id"],
                "name": login_data["name"],
            },
        )
        page.goto(f"{frontend_url}/dashboard")
        expect(page).to_have_url(re.compile(r"/dashboard$"))
        expect(page.locator("nav")).to_be_visible()
        expect(page.locator("h1").filter(has_text="概览")).to_be_visible()

        return page

    def test_sidebar_navigation_matches_current_product(
        self, authenticated_page: Page
    ):
        page = authenticated_page
        nav = page.locator("nav")

        # Current pure-forwarding menu only. Legacy user/shared/subscription
        # entries must not come back.
        expect(nav.locator("button")).to_have_count(5)
        for removed in ("用户", "共享", "订阅", "节点", "内核"):
            expect(
                nav.get_by_role("button", name=removed, exact=True)
            ).to_have_count(0)

        destinations = [
            ("概览", "/dashboard", "概览"),
            ("服务器", "/node", "服务器"),
            ("隧道", "/tunnel", "隧道"),
            ("转发规则", "/forward", "转发规则"),
            ("设置", "/config", "网站配置"),
        ]

        for menu_label, path, heading in destinations:
            menu_button = nav.get_by_role("button", name=menu_label, exact=True)

            expect(menu_button).to_be_visible()
            menu_button.click()
            expect(page).to_have_url(re.compile(rf"{re.escape(path)}$"))
            expect(page.locator("h1").filter(has_text=heading)).to_be_visible()

    def test_profile_shows_authenticated_account(
        self, authenticated_page: Page, frontend_url: str
    ):
        page = authenticated_page
        page.goto(f"{frontend_url}/profile")
        expect(page).to_have_url(re.compile(r"/profile$"))
        expect(page.locator("h1").filter(has_text="账户")).to_be_visible()
        expect(page.get_by_text("admin_user", exact=True).first).to_be_visible()

    def test_dashboard_responsive_layout(self, authenticated_page: Page):
        page = authenticated_page
        heading = page.locator("h1").filter(has_text="概览")

        expect(heading).to_be_visible()
        page.set_viewport_size({"width": 375, "height": 667})
        expect(heading).to_be_visible()
        page.set_viewport_size({"width": 1920, "height": 1080})
        expect(heading).to_be_visible()
